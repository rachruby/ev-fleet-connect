package redis

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/rachruby/ev-fleet-connect/internal/models"
	"github.com/redis/go-redis/v9"
)

const (
	TelemetryChannel = "station:telemetry"
	CommandQueueKey  = "station:commands:"
	StationStatusKey = "station:status:"
	TelemetryTTL     = 60 * time.Second
)

func NewClient(redisURL string) *redis.Client {
	if redisURL == "" {
		redisURL = "redis://localhost:6379"
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Fatalf("Invalid Redis URL: %v", err)
	}
	return redis.NewClient(opts)
}

// PublishTelemetry pushes telemetry to Redis pub/sub and caches latest state
func PublishTelemetry(ctx context.Context, rdb *redis.Client, t *models.Telemetry) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}

	// Cache latest telemetry with TTL
	cacheKey := StationStatusKey + t.StationID
	if err := rdb.Set(ctx, cacheKey, data, TelemetryTTL).Err(); err != nil {
		return err
	}

	// Publish to subscribers (real-time dashboard updates)
	return rdb.Publish(ctx, TelemetryChannel+":"+t.StationID, data).Err()
}

// GetLatestTelemetry fetches cached telemetry from Redis
func GetLatestTelemetry(ctx context.Context, rdb *redis.Client, stationID string) (*models.Telemetry, error) {
	data, err := rdb.Get(ctx, StationStatusKey+stationID).Bytes()
	if err != nil {
		return nil, err
	}
	var t models.Telemetry
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// EnqueueCommand pushes an async command to the station's command queue
func EnqueueCommand(ctx context.Context, rdb *redis.Client, cmd *models.Command) error {
	data, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	return rdb.RPush(ctx, CommandQueueKey+cmd.StationID, data).Err()
}

// GetPendingCommands fetches all pending commands for a station
func GetPendingCommands(ctx context.Context, rdb *redis.Client, stationID string) ([]*models.Command, error) {
	items, err := rdb.LRange(ctx, CommandQueueKey+stationID, 0, -1).Result()
	if err != nil {
		return nil, err
	}

	var commands []*models.Command
	for _, item := range items {
		var cmd models.Command
		if err := json.Unmarshal([]byte(item), &cmd); err != nil {
			log.Printf("Failed to unmarshal command %s: %v", item, err)
			continue
		}
		commands = append(commands, &cmd)
	}
	return commands, nil
}

// StartTelemetryListener runs a background pub/sub listener for telemetry events
func StartTelemetryListener(ctx context.Context, rdb *redis.Client) {
	pubsub := rdb.PSubscribe(ctx, TelemetryChannel+":*")
	defer pubsub.Close()

	log.Println("Telemetry pub/sub listener started")

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-pubsub.Channel():
			if !ok {
				return
			}
			var t models.Telemetry
			if err := json.Unmarshal([]byte(msg.Payload), &t); err != nil {
				log.Printf("Failed to parse telemetry: %v", err)
				continue
			}
			log.Printf("[TELEMETRY] Station %s | Status: %s | Power: %.2fkW | Temp: %.1f°C",
				t.StationID, t.Status, t.PowerKW, t.TempCelsius)
		}
	}
}
