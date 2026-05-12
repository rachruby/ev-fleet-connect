package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rachruby/ev-fleet-connect/internal/models"
	redisclient "github.com/rachruby/ev-fleet-connect/internal/redis"
	"github.com/redis/go-redis/v9"
)

type StationHandler struct {
	db  *pgxpool.Pool
	rdb *redis.Client
}

func NewStationHandler(db *pgxpool.Pool, rdb *redis.Client) *StationHandler {
	return &StationHandler{db: db, rdb: rdb}
}

func (h *StationHandler) Register(c *gin.Context) {
	var req struct {
		Name     string `json:"name" binding:"required"`
		Location string `json:"location" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ownerID := c.GetString("user_id")
	var station models.Station
	err := h.db.QueryRow(c, `
		INSERT INTO stations (name, location, status, owner_id)
		VALUES ($1, $2, 'offline', $3)
		RETURNING id, name, location, status, owner_id, created_at, updated_at
	`, req.Name, req.Location, ownerID).Scan(
		&station.ID, &station.Name, &station.Location,
		&station.Status, &station.OwnerID, &station.CreatedAt, &station.UpdatedAt,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to register station"})
		return
	}
	c.JSON(http.StatusCreated, station)
}

func (h *StationHandler) List(c *gin.Context) {
	rows, err := h.db.Query(c, `
		SELECT id, name, location, status, owner_id, created_at, updated_at
		FROM stations ORDER BY created_at DESC
	`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch stations"})
		return
	}
	defer rows.Close()

	var stations []models.Station
	for rows.Next() {
		var s models.Station
		if err := rows.Scan(&s.ID, &s.Name, &s.Location, &s.Status,
			&s.OwnerID, &s.CreatedAt, &s.UpdatedAt); err != nil {
			continue
		}
		stations = append(stations, s)
	}
	c.JSON(http.StatusOK, stations)
}

func (h *StationHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var s models.Station
	err := h.db.QueryRow(c, `
		SELECT id, name, location, status, owner_id, created_at, updated_at
		FROM stations WHERE id = $1
	`, id).Scan(&s.ID, &s.Name, &s.Location, &s.Status,
		&s.OwnerID, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "station not found"})
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *StationHandler) UpdateStatus(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Status models.StationStatus `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	_, err := h.db.Exec(c, `
		UPDATE stations SET status = $1, updated_at = NOW() WHERE id = $2
	`, req.Status, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update status"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"station_id": id, "status": req.Status})
}

func (h *StationHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	_, err := h.db.Exec(c, `DELETE FROM stations WHERE id = $1`, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete station"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "station deleted"})
}

func (h *StationHandler) PublishTelemetry(c *gin.Context) {
	stationID := c.Param("id")
	var t models.Telemetry
	if err := c.ShouldBindJSON(&t); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	t.StationID = stationID
	t.Timestamp = time.Now()

	if err := redisclient.PublishTelemetry(c, h.rdb, &t); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to publish telemetry"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "telemetry published", "station_id": stationID})
}

func (h *StationHandler) GetTelemetry(c *gin.Context) {
	stationID := c.Param("id")
	t, err := redisclient.GetLatestTelemetry(c, h.rdb, stationID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no telemetry available"})
		return
	}
	c.JSON(http.StatusOK, t)
}

func (h *StationHandler) SendCommand(c *gin.Context) {
	stationID := c.Param("id")
	var req struct {
		Type    string `json:"type" binding:"required"`
		Payload string `json:"payload"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cmd := &models.Command{
		ID:        uuid.New().String(),
		StationID: stationID,
		Type:      req.Type,
		Payload:   req.Payload,
		IssuedAt:  time.Now(),
		IssuedBy:  c.GetString("user_id"),
	}

	if err := redisclient.EnqueueCommand(c, h.rdb, cmd); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enqueue command"})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"message": "command queued", "command_id": cmd.ID})
}

func (h *StationHandler) GetPendingCommands(c *gin.Context) {
	stationID := c.Param("id")
	commands, err := redisclient.GetPendingCommands(c, h.rdb, stationID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch commands"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"station_id": stationID, "commands": commands})
}
