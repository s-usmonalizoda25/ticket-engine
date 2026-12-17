FROM golang:1.26-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /ticket-engine ./cmd/app

FROM alpine:3.20
# Запуск не от root: если сервис взломают, у процесса будет меньше прав.
RUN adduser -D app
USER app
COPY --from=builder /ticket-engine /ticket-engine
EXPOSE 8080
ENTRYPOINT ["/ticket-engine"]
