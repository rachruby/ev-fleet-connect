package models

import "time"

type StationStatus string

const (
	StatusAvailable StationStatus = "available"
	StatusCharging  StationStatus = "charging"
	StatusFaulted   StationStatus = "faulted"
	StatusOffline   StationStatus = "offline"
)

type Station struct {
	ID        string        `json:"id" db:"id"`
	Name      string        `json:"name" db:"name"`
	Location  string        `json:"location" db:"location"`
	Status    StationStatus `json:"status" db:"status"`
	OwnerID   string        `json:"owner_id" db:"owner_id"`
	CreatedAt time.Time     `json:"created_at" db:"created_at"`
	UpdatedAt time.Time     `json:"updated_at" db:"updated_at"`
}

type ChargeSession struct {
	ID        string     `json:"id" db:"id"`
	StationID string     `json:"station_id" db:"station_id"`
	UserID    string     `json:"user_id" db:"user_id"`
	StartTime time.Time  `json:"start_time" db:"start_time"`
	EndTime   *time.Time `json:"end_time,omitempty" db:"end_time"`
	EnergyKWh float64    `json:"energy_kwh" db:"energy_kwh"`
	CostUSD   float64    `json:"cost_usd" db:"cost_usd"`
	Active    bool       `json:"active" db:"active"`
}

type Telemetry struct {
	StationID   string        `json:"station_id"`
	Status      StationStatus `json:"status"`
	PowerKW     float64       `json:"power_kw"`
	VoltageV    float64       `json:"voltage_v"`
	CurrentA    float64       `json:"current_a"`
	TempCelsius float64       `json:"temp_celsius"`
	Timestamp   time.Time     `json:"timestamp"`
}

type Command struct {
	ID        string    `json:"id"`
	StationID string    `json:"station_id"`
	Type      string    `json:"type"` // "start_charge", "stop_charge", "reset"
	Payload   string    `json:"payload,omitempty"`
	IssuedAt  time.Time `json:"issued_at"`
	IssuedBy  string    `json:"issued_by"`
}

type User struct {
	ID           string    `json:"id" db:"id"`
	Email        string    `json:"email" db:"email"`
	PasswordHash string    `json:"-" db:"password_hash"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}
