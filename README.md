# ticket-engine

A small Go service that sells event tickets **without overselling** under concurrent load.

The core is `BuyTicket`: the event row is locked with `SELECT … FOR UPDATE` inside a transaction,
the remaining count is checked and decremented, and the ticket is inserted — all in one transaction.
Two buyers can never take the last ticket at the same time, and the database also guards it with
`CHECK (tickets_left >= 0)`. Ticket status changes are written to `audit_logs` by a trigger.

## Tech stack

Go (net/http) · PostgreSQL · pgx · golang-migrate · zap · Docker Compose · GitHub Actions

## Architecture

```
cmd/app                     entry point, graceful shutdown
config                      environment configuration
internal/domain             entities, errors, repository interfaces
internal/usecase            business logic
internal/repository/postgres  pgx implementation (transaction with row lock)
internal/delivery/http      HTTP handlers and routing
migrations                  SQL schema, indexes, audit trigger
```

## Run

```bash
docker compose up --build
```

This starts Postgres, applies migrations and runs the service on http://localhost:8080.

Locally without Docker: `cp .env.example .env`, run migrations, then `go run ./cmd/app`.

## API

| Method | Path | Body |
| --- | --- | --- |
| POST | `/api/v1/users` | `{"email": "ali@example.com", "name": "Ali"}` |
| POST | `/api/v1/events` | `{"title": "Concert", "total_tickets": 100, "price": 50}` |
| GET | `/api/v1/events/{id}` | — |
| POST | `/api/v1/tickets/buy` | `{"event_id": 1, "user_id": 1}` |

Responses: `201` created, `400` invalid input, `404` user or event not found,
`409` sold out or email already exists.

```bash
curl -X POST localhost:8080/api/v1/users -d '{"email":"ali@example.com","name":"Ali"}'
curl -X POST localhost:8080/api/v1/events -d '{"title":"Concert","total_tickets":2,"price":50}'
curl -X POST localhost:8080/api/v1/tickets/buy -d '{"event_id":1,"user_id":1}'
```

## Tests

```bash
go test -race ./...
```

Unit tests cover input validation, HTTP status codes and a use-case test where 50 goroutines buy
10 tickets at once (exactly 10 succeed). The row lock itself is tested against a real database
only manually so far — an integration test with testcontainers is the next step.

## Scope

Authentication is out of scope: the service expects to run behind a gateway that has already
authenticated the user and passes a trusted `user_id`.
