package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rachruby/ev-fleet-connect/internal/auth"
	"github.com/rachruby/ev-fleet-connect/internal/models"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

// ── Session Handler ──────────────────────────────────────────────────────────

type SessionHandler struct {
	db  *pgxpool.Pool
	rdb *redis.Client
}

func NewSessionHandler(db *pgxpool.Pool, rdb *redis.Client) *SessionHandler {
	return &SessionHandler{db: db, rdb: rdb}
}

func (h *SessionHandler) Start(c *gin.Context) {
	stationID := c.Param("id")
	userID := c.GetString("user_id")

	// Check station is available
	var status string
	err := h.db.QueryRow(c, `SELECT status FROM stations WHERE id = $1`, stationID).Scan(&status)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "station not found"})
		return
	}
	if status != string(models.StatusAvailable) {
		c.JSON(http.StatusConflict, gin.H{"error": "station is not available", "current_status": status})
		return
	}

	// Start session and update station status atomically
	tx, err := h.db.Begin(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "transaction failed"})
		return
	}
	defer tx.Rollback(c)

	var session models.ChargeSession
	err = tx.QueryRow(c, `
		INSERT INTO charge_sessions (station_id, user_id)
		VALUES ($1, $2)
		RETURNING id, station_id, user_id, start_time, energy_kwh, cost_usd, active
	`, stationID, userID).Scan(
		&session.ID, &session.StationID, &session.UserID,
		&session.StartTime, &session.EnergyKWh, &session.CostUSD, &session.Active,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start session"})
		return
	}

	_, err = tx.Exec(c, `UPDATE stations SET status = 'charging', updated_at = NOW() WHERE id = $1`, stationID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update station"})
		return
	}

	if err := tx.Commit(c); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "commit failed"})
		return
	}

	c.JSON(http.StatusCreated, session)
}

func (h *SessionHandler) Stop(c *gin.Context) {
	stationID := c.Param("id")
	userID := c.GetString("user_id")

	var req struct {
		EnergyKWh float64 `json:"energy_kwh"`
		CostUSD   float64 `json:"cost_usd"`
	}
	c.ShouldBindJSON(&req)

	endTime := time.Now()

	tx, err := h.db.Begin(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "transaction failed"})
		return
	}
	defer tx.Rollback(c)

	var session models.ChargeSession
	err = tx.QueryRow(c, `
		UPDATE charge_sessions
		SET end_time = $1, energy_kwh = $2, cost_usd = $3, active = FALSE
		WHERE station_id = $4 AND user_id = $5 AND active = TRUE
		RETURNING id, station_id, user_id, start_time, end_time, energy_kwh, cost_usd, active
	`, endTime, req.EnergyKWh, req.CostUSD, stationID, userID).Scan(
		&session.ID, &session.StationID, &session.UserID,
		&session.StartTime, &session.EndTime, &session.EnergyKWh,
		&session.CostUSD, &session.Active,
	)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no active session found"})
		return
	}

	_, err = tx.Exec(c, `UPDATE stations SET status = 'available', updated_at = NOW() WHERE id = $1`, stationID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update station"})
		return
	}

	if err := tx.Commit(c); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "commit failed"})
		return
	}

	c.JSON(http.StatusOK, session)
}

func (h *SessionHandler) List(c *gin.Context) {
	stationID := c.Param("id")
	rows, err := h.db.Query(c, `
		SELECT id, station_id, user_id, start_time, end_time, energy_kwh, cost_usd, active
		FROM charge_sessions WHERE station_id = $1 ORDER BY start_time DESC
	`, stationID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch sessions"})
		return
	}
	defer rows.Close()

	var sessions []models.ChargeSession
	for rows.Next() {
		var s models.ChargeSession
		rows.Scan(&s.ID, &s.StationID, &s.UserID, &s.StartTime,
			&s.EndTime, &s.EnergyKWh, &s.CostUSD, &s.Active)
		sessions = append(sessions, s)
	}
	c.JSON(http.StatusOK, sessions)
}

func (h *SessionHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var s models.ChargeSession
	err := h.db.QueryRow(c, `
		SELECT id, station_id, user_id, start_time, end_time, energy_kwh, cost_usd, active
		FROM charge_sessions WHERE id = $1
	`, id).Scan(&s.ID, &s.StationID, &s.UserID, &s.StartTime,
		&s.EndTime, &s.EnergyKWh, &s.CostUSD, &s.Active)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}
	c.JSON(http.StatusOK, s)
}

// ── Auth Handler ─────────────────────────────────────────────────────────────

type AuthHandler struct {
	db     *pgxpool.Pool
	jwtSvc *auth.JWTService
}

func NewAuthHandler(db *pgxpool.Pool, jwtSvc *auth.JWTService) *AuthHandler {
	return &AuthHandler{db: db, jwtSvc: jwtSvc}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required,min=8"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to hash password"})
		return
	}

	var user models.User
	err = h.db.QueryRow(c, `
		INSERT INTO users (email, password_hash) VALUES ($1, $2)
		RETURNING id, email, created_at
	`, req.Email, string(hash)).Scan(&user.ID, &user.Email, &user.CreatedAt)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
		return
	}

	token, _ := h.jwtSvc.Generate(user.ID, user.Email)
	c.JSON(http.StatusCreated, gin.H{"token": token, "user": user})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var user models.User
	err := h.db.QueryRow(c, `
		SELECT id, email, password_hash FROM users WHERE email = $1
	`, req.Email).Scan(&user.ID, &user.Email, &user.PasswordHash)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	token, _ := h.jwtSvc.Generate(user.ID, user.Email)
	c.JSON(http.StatusOK, gin.H{"token": token, "user_id": user.ID})
}
