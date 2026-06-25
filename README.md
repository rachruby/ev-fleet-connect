# EV Fleet Connect

A real-time EV charging station management API built with Go, Redis, and PostgreSQL — simulating the backend architecture of a fleet connectivity platform

## Architecture

```
┌─────────────┐     JWT Auth      ┌─────────────────┐
│   React UI  │ ◄────────────────► │   Go REST API   │
└─────────────┘                    └────────┬────────┘
                                            │
                          ┌─────────────────┼─────────────────┐
                          │                 │                  │
                   ┌──────▼──────┐  ┌───────▼───────┐  ┌─────▼──────┐
                   │ PostgreSQL  │  │     Redis      │  │  Pub/Sub   │
                   │  Sessions   │  │  Telemetry     │  │  Listener  │
                   │  Stations   │  │  Command Queue │  │            │
                   └─────────────┘  └───────────────┘  └────────────┘
```
The telemetry pub/sub listener runs as a background goroutine 
on server start (cmd/server/main.go) — subscribing to all 
station:telemetry:* channels via Redis PSubscribe.

## Key Features

- **Real-time telemetry** via Redis pub/sub — station power, voltage, temperature streamed live
- **Async command queue** — send start/stop/reset commands to stations via Redis list queue
- **JWT authentication** — secure station-to-server and user-to-server communication
- **PostgreSQL persistence** — charge sessions, station registry, user management
- **Redis caching** — latest telemetry cached with TTL for fast retrieval
- **Docker** — fully containerized with docker-compose for local dev

## API Endpoints

### Auth
```
POST /api/v1/auth/register     Register a new user
POST /api/v1/auth/login        Login and get JWT token
```

### Stations
```
POST   /api/v1/stations              Register a new charging station
GET    /api/v1/stations              List all stations
GET    /api/v1/stations/:id          Get station details
PUT    /api/v1/stations/:id/status   Update station status
DELETE /api/v1/stations/:id          Remove a station
```

### Telemetry (Redis pub/sub)
```
POST /api/v1/stations/:id/telemetry   Publish telemetry (power, voltage, temp)
GET  /api/v1/stations/:id/telemetry   Get latest cached telemetry
```

### Charge Sessions
```
POST /api/v1/stations/:id/sessions/start   Start a charge session
POST /api/v1/stations/:id/sessions/stop    Stop active session
GET  /api/v1/stations/:id/sessions         List sessions for station
GET  /api/v1/sessions/:id                  Get session details
```

### Command Queue (async)
```
POST /api/v1/stations/:id/commands           Enqueue command (start_charge, stop_charge, reset)
GET  /api/v1/stations/:id/commands/pending   Get pending commands
```

## Quick Start

```bash
# Clone and setup
git clone https://github.com/rachruby/ev-fleet-connect
cd ev-fleet-connect
cp .env.example .env

# Run with Docker
docker-compose up --build

# API available at http://localhost:8080
```

## Local Development (without Docker)

```bash
# Prerequisites: Go 1.21+, PostgreSQL, Redis

go mod tidy
go run ./cmd/server
```

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Language | Go 1.21 |
| Web Framework | Gin |
| Database | PostgreSQL 16 (pgx driver) |
| Cache & Messaging | Redis 7 (pub/sub + command queue) |
| Auth | JWT (golang-jwt) |
| Containerization | Docker + docker-compose |

## Example Usage

```bash
# Register
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"fleet@tesla.com","password":"secret123"}'

# Login → get token
TOKEN=$(curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"fleet@tesla.com","password":"secret123"}' | jq -r '.token')

# Register a station
curl -X POST http://localhost:8080/api/v1/stations \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Station A","location":"Palo Alto, CA"}'

# Publish telemetry
curl -X POST http://localhost:8080/api/v1/stations/{id}/telemetry \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"status":"charging","power_kw":50.2,"voltage_v":400,"current_a":125.5,"temp_celsius":32.1}'

# Send async command
curl -X POST http://localhost:8080/api/v1/stations/{id}/commands \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"type":"stop_charge"}'
```
# ev-fleet-connect
