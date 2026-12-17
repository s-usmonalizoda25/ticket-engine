package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/s-usmonalizoda25/ticket-engine/internal/domain"
	"github.com/s-usmonalizoda25/ticket-engine/internal/usecase"
	"go.uber.org/zap"
)

// Ограничение тела запроса: защищает от огромных JSON.
const maxBodyBytes = 1 << 20

type TicketHandler struct {
	ticketUC *usecase.TicketUseCase
	log      *zap.Logger
}

func NewTicketHandler(ticketUC *usecase.TicketUseCase, log *zap.Logger) *TicketHandler {
	return &TicketHandler{
		ticketUC: ticketUC,
		log:      log,
	}
}

func (h *TicketHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/users", h.CreateUser)
	mux.HandleFunc("POST /api/v1/events", h.CreateEvent)
	mux.HandleFunc("GET /api/v1/events/{id}", h.GetEvent)
	mux.HandleFunc("POST /api/v1/tickets/buy", h.BuyTicket)
}

func (h *TicketHandler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		h.writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "invalid request body"})
		return false
	}
	return true
}

func (h *TicketHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if !h.decode(w, r, &req) {
		return
	}
	user, err := h.ticketUC.CreateUser(r.Context(), req.Email, req.Name)
	if err != nil {
		h.writeError(w, "failed to create user", err)
		return
	}
	h.writeJSON(w, http.StatusCreated, user)
}

func (h *TicketHandler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	var req CreateEventRequest
	if !h.decode(w, r, &req) {
		return
	}
	event, err := h.ticketUC.CreateEvent(r.Context(), req.Title, req.TotalTickets, req.Price)
	if err != nil {
		h.writeError(w, "failed to create event", err)
		return
	}
	h.writeJSON(w, http.StatusCreated, event)
}

func (h *TicketHandler) GetEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		h.writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: "invalid event id"})
		return
	}
	event, err := h.ticketUC.GetEvent(r.Context(), id)
	if err != nil {
		h.writeError(w, "failed to get event", err)
		return
	}
	h.writeJSON(w, http.StatusOK, event)
}

func (h *TicketHandler) BuyTicket(w http.ResponseWriter, r *http.Request) {
	var req BuyTicketRequest
	if !h.decode(w, r, &req) {
		return
	}

	ticket, err := h.ticketUC.BuyTicket(r.Context(), req.EventID, req.UserID)
	if err != nil {
		h.writeError(w, "failed to process ticket purchase", err,
			zap.Int64("event_id", req.EventID),
			zap.Int64("user_id", req.UserID),
		)
		return
	}

	h.log.Info("Ticket purchased via HTTP API",
		zap.Int64("ticket_id", ticket.ID),
		zap.Int64("user_id", ticket.UserID),
	)

	h.writeJSON(w, http.StatusCreated, BuyTicketResponse{
		TicketID: ticket.ID,
		EventID:  ticket.EventID,
		UserID:   ticket.UserID,
		Status:   string(ticket.Status),
		Message:  "Ticket successfully purchased",
	})
}

// writeError переводит доменные ошибки в HTTP-статусы. Раньше неверные id
// давали 500, хотя это ошибка клиента.
func (h *TicketHandler) writeError(w http.ResponseWriter, msg string, err error, fields ...zap.Field) {
	fields = append(fields, zap.Error(err))
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		h.log.Warn(msg, fields...)
		h.writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrNotFound):
		h.log.Warn(msg, fields...)
		h.writeJSON(w, http.StatusNotFound, ErrorResponse{Error: "user or event not found"})
	case errors.Is(err, domain.ErrAlreadyExists):
		h.log.Warn(msg, fields...)
		h.writeJSON(w, http.StatusConflict, ErrorResponse{Error: "already exists"})
	case errors.Is(err, domain.ErrNoTicketsLeft):
		h.log.Warn(msg, fields...)
		h.writeJSON(w, http.StatusConflict, ErrorResponse{Error: "no tickets left for this event"})
	default:
		h.log.Error(msg, fields...)
		h.writeJSON(w, http.StatusInternalServerError, ErrorResponse{Error: "internal server error"})
	}
}

func (h *TicketHandler) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
