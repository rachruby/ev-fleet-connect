package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/ev_fleet?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("unable to connect to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("database ping failed: %w", err)
	}
	return pool, nil
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrations := []string{
		`CREATE EXTENSION IF NOT EXISTS "pgcrypto"`,

		`CREATE TABLE IF NOT EXISTS users (
			id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			email       TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			created_at  TIMESTAMPTZ DEFAULT NOW()
		)`,

		`CREATE TABLE IF NOT EXISTS stations (
			id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			name        TEXT NOT NULL,
			location    TEXT NOT NULL,
			status      TEXT NOT NULL DEFAULT 'offline',
			owner_id    UUID REFERENCES users(id) ON DELETE CASCADE,
			created_at  TIMESTAMPTZ DEFAULT NOW(),
			updated_at  TIMESTAMPTZ DEFAULT NOW()
		)`,

		`CREATE TABLE IF NOT EXISTS charge_sessions (
			id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			station_id  UUID REFERENCES stations(id) ON DELETE CASCADE,
			user_id     UUID REFERENCES users(id) ON DELETE CASCADE,
			start_time  TIMESTAMPTZ DEFAULT NOW(),
			end_time    TIMESTAMPTZ,
			energy_kwh  FLOAT DEFAULT 0,
			cost_usd    FLOAT DEFAULT 0,
			active      BOOLEAN DEFAULT TRUE
		)`,

		`CREATE INDEX IF NOT EXISTS idx_sessions_station ON charge_sessions(station_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_user ON charge_sessions(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_stations_owner ON stations(owner_id)`,
	}

	for _, m := range migrations {
		if _, err := pool.Exec(ctx, m); err != nil {
			return fmt.Errorf("migration failed: %w\nQuery: %s", err, m)
		}
	}
	return nil
}
