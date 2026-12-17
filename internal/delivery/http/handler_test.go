package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/s-usmonalizoda25/ticket-engine/internal/domain"
	"github.com/s-usmonalizoda25/ticket-engine/internal/usecase"
	"go.uber.org/zap"
)

// Минимальные репозитории в памяти: одно мероприятие на 1 билет и один пользователь.
type users struct{}

func (users) Create(context.Context, *domain.User) error { return domain.ErrAlreadyExists }
func (users) GetByID(_ context.Context, id int64) (*domain.User, error) {
	if id != 1 {
		return nil, domain.ErrNotFound
	}
	return &domain.User{ID: 1}, nil
}

type events struct{}

func (events) Create(_ context.Context, e *domain.Event) error { e.ID = 7; return nil }
func (events) GetByID(_ context.Context, id int64) (*domain.Event, error) {
	if id != 7 {
		return nil, domain.ErrNotFound
	}
	return &domain.Event{ID: 7, Title: "Show", TotalTickets: 1, TicketsLeft: 1}, nil
}

type tickets struct{ left *int }

func (tickets) Create(context.Context, *domain.Ticket) error { return nil }
func (tickets) GetByID(context.Context, int64) (*domain.Ticket, error) {
	return nil, domain.ErrNotFound
}
func (t tickets) BuyTicketTx(_ context.Context, eventID, userID int64) (*domain.Ticket, error) {
	if eventID != 7 {
		return nil, domain.ErrNotFound
	}
	if *t.left == 0 {
		return nil, domain.ErrNoTicketsLeft
	}
	*t.left--
	return &domain.Ticket{ID: 1, EventID: eventID, UserID: userID, Status: domain.TicketStatusPurchased}, nil
}

func newServer() *http.ServeMux {
	left := 1
	uc := usecase.NewTicketUseCase(tickets{&left}, users{}, events{})
	mux := http.NewServeMux()
	NewTicketHandler(uc, zap.NewNop()).RegisterRoutes(mux)
	return mux
}

func call(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func TestBuyTicket_Statuses(t *testing.T) {
	mux := newServer()

	tests := []struct {
		name string
		body string
		want int
	}{
		{"broken json", `{`, http.StatusBadRequest},
		// Регрессия: раньше неверные id давали 500.
		{"zero ids", `{"event_id":0,"user_id":0}`, http.StatusBadRequest},
		{"unknown user", `{"event_id":7,"user_id":2}`, http.StatusNotFound},
		{"unknown event", `{"event_id":8,"user_id":1}`, http.StatusNotFound},
		{"success", `{"event_id":7,"user_id":1}`, http.StatusCreated},
		{"sold out", `{"event_id":7,"user_id":1}`, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if w := call(mux, http.MethodPost, "/api/v1/tickets/buy", tt.body); w.Code != tt.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tt.want, w.Body)
			}
		})
	}
}

func TestBuyTicket_ResponseHasStatusField(t *testing.T) {
	w := call(newServer(), http.MethodPost, "/api/v1/tickets/buy", `{"event_id":7,"user_id":1}`)
	var resp BuyTicketResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if resp.Status != string(domain.TicketStatusPurchased) {
		t.Fatalf("got status %q", resp.Status)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q", ct)
	}
}

func TestEvents(t *testing.T) {
	mux := newServer()

	if w := call(mux, http.MethodPost, "/api/v1/events", `{"title":"Show","total_tickets":10,"price":50}`); w.Code != http.StatusCreated {
		t.Fatalf("create: got %d", w.Code)
	}
	if w := call(mux, http.MethodPost, "/api/v1/events", `{"title":"","total_tickets":10}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid create: got %d", w.Code)
	}
	if w := call(mux, http.MethodGet, "/api/v1/events/7", ""); w.Code != http.StatusOK {
		t.Fatalf("get: got %d", w.Code)
	}
	if w := call(mux, http.MethodGet, "/api/v1/events/abc", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id: got %d", w.Code)
	}
	if w := call(mux, http.MethodGet, "/api/v1/events/8", ""); w.Code != http.StatusNotFound {
		t.Fatalf("missing: got %d", w.Code)
	}
}

func TestCreateUser_Conflict(t *testing.T) {
	if w := call(newServer(), http.MethodPost, "/api/v1/users", `{"email":"a@b.c","name":"Ali"}`); w.Code != http.StatusConflict {
		t.Fatalf("got %d", w.Code)
	}
}
