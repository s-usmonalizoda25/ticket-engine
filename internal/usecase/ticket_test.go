package usecase

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/s-usmonalizoda25/ticket-engine/internal/domain"
)

// memStore — общее хранилище для фейковых репозиториев. Мьютекс играет роль
// блокировки строки (SELECT ... FOR UPDATE) в настоящей базе.
type memStore struct {
	mu      sync.Mutex
	users   map[int64]*domain.User
	events  map[int64]*domain.Event
	tickets []*domain.Ticket
	nextID  int64
}

func newStore() *memStore {
	return &memStore{users: map[int64]*domain.User{}, events: map[int64]*domain.Event{}, nextID: 1}
}

func (s *memStore) id() int64 { s.nextID++; return s.nextID - 1 }

type userRepo struct{ *memStore }

func (r userRepo) Create(_ context.Context, u *domain.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.users {
		if existing.Email == u.Email {
			return domain.ErrAlreadyExists
		}
	}
	u.ID = r.id()
	r.users[u.ID] = u
	return nil
}

func (r userRepo) GetByID(_ context.Context, id int64) (*domain.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return u, nil
}

type eventRepo struct{ *memStore }

func (r eventRepo) Create(_ context.Context, e *domain.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e.ID = r.id()
	r.events[e.ID] = e
	return nil
}

func (r eventRepo) GetByID(_ context.Context, id int64) (*domain.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.events[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return e, nil
}

type ticketRepo struct{ *memStore }

func (r ticketRepo) Create(context.Context, *domain.Ticket) error { return nil }
func (r ticketRepo) GetByID(context.Context, int64) (*domain.Ticket, error) {
	return nil, domain.ErrNotFound
}

func (r ticketRepo) BuyTicketTx(_ context.Context, eventID, userID int64) (*domain.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.events[eventID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if e.TicketsLeft <= 0 {
		return nil, domain.ErrNoTicketsLeft
	}
	e.TicketsLeft--
	t := &domain.Ticket{ID: r.id(), EventID: eventID, UserID: userID, Status: domain.TicketStatusPurchased}
	r.tickets = append(r.tickets, t)
	return t, nil
}

func newUseCase() (*TicketUseCase, *memStore) {
	s := newStore()
	return NewTicketUseCase(ticketRepo{s}, userRepo{s}, eventRepo{s}), s
}

func TestBuyTicket_InvalidInput(t *testing.T) {
	uc, _ := newUseCase()
	for _, ids := range [][2]int64{{0, 1}, {1, 0}, {-1, 5}} {
		if _, err := uc.BuyTicket(context.Background(), ids[0], ids[1]); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("%v: want ErrInvalidInput, got %v", ids, err)
		}
	}
}

func TestBuyTicket_NotFound(t *testing.T) {
	uc, _ := newUseCase()
	user, _ := uc.CreateUser(context.Background(), "a@b.c", "Ali")

	if _, err := uc.BuyTicket(context.Background(), 1, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing user: got %v", err)
	}
	if _, err := uc.BuyTicket(context.Background(), 999, user.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing event: got %v", err)
	}
}

func TestBuyTicket_ConcurrentBuyersNeverOversell(t *testing.T) {
	uc, store := newUseCase()
	ctx := context.Background()
	user, _ := uc.CreateUser(ctx, "a@b.c", "Ali")
	event, err := uc.CreateEvent(ctx, "Concert", 10, 100)
	if err != nil {
		t.Fatal(err)
	}

	const buyers = 50
	var wg sync.WaitGroup
	var mu sync.Mutex
	sold, rejected := 0, 0
	for i := 0; i < buyers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := uc.BuyTicket(ctx, event.ID, user.ID)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				sold++
			case errors.Is(err, domain.ErrNoTicketsLeft):
				rejected++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()

	if sold != 10 || rejected != buyers-10 {
		t.Fatalf("sold %d, rejected %d", sold, rejected)
	}
	if left := store.events[event.ID].TicketsLeft; left != 0 {
		t.Fatalf("tickets left: %d", left)
	}
}

func TestCreateEvent_Validation(t *testing.T) {
	uc, _ := newUseCase()
	ctx := context.Background()

	if _, err := uc.CreateEvent(ctx, " ", 10, 1); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("empty title: got %v", err)
	}
	if _, err := uc.CreateEvent(ctx, "Show", 0, 1); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("zero tickets: got %v", err)
	}
	e, err := uc.CreateEvent(ctx, "Show", 5, 0)
	if err != nil {
		t.Fatalf("free event must be allowed: %v", err)
	}
	if e.TicketsLeft != 5 {
		t.Fatalf("tickets_left must start at total, got %d", e.TicketsLeft)
	}
}

func TestCreateUser(t *testing.T) {
	uc, _ := newUseCase()
	ctx := context.Background()

	if _, err := uc.CreateUser(ctx, "not-an-email", "Ali"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("bad email: got %v", err)
	}
	if _, err := uc.CreateUser(ctx, "a@b.c", "Ali"); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.CreateUser(ctx, "a@b.c", "Ali"); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Fatalf("duplicate email: got %v", err)
	}
}
