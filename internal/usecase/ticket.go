package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/s-usmonalizoda25/ticket-engine/internal/domain"
)

type TicketUseCase struct {
	ticketRepo domain.TicketRepository
	userRepo   domain.UserRepository
	eventRepo  domain.EventRepository
}

func NewTicketUseCase(
	tr domain.TicketRepository,
	ur domain.UserRepository,
	er domain.EventRepository,
) *TicketUseCase {
	return &TicketUseCase{
		ticketRepo: tr,
		userRepo:   ur,
		eventRepo:  er,
	}
}

// BuyTicket покупает один билет. Количество билетов проверяется и уменьшается
// внутри транзакции с SELECT ... FOR UPDATE (см. репозиторий), поэтому два
// покупателя не смогут забрать последний билет одновременно.
func (uc *TicketUseCase) BuyTicket(ctx context.Context, eventID, userID int64) (*domain.Ticket, error) {
	if eventID <= 0 || userID <= 0 {
		return nil, fmt.Errorf("%w: event_id and user_id must be positive", domain.ErrInvalidInput)
	}

	if _, err := uc.userRepo.GetByID(ctx, userID); err != nil {
		return nil, fmt.Errorf("user check failed: %w", err)
	}

	ticket, err := uc.ticketRepo.BuyTicketTx(ctx, eventID, userID)
	if err != nil {
		return nil, fmt.Errorf("purchase failed: %w", err)
	}

	return ticket, nil
}

func (uc *TicketUseCase) CreateUser(ctx context.Context, email, name string) (*domain.User, error) {
	email, name = strings.TrimSpace(email), strings.TrimSpace(name)
	if !strings.Contains(email, "@") || name == "" {
		return nil, fmt.Errorf("%w: valid email and name are required", domain.ErrInvalidInput)
	}

	user := &domain.User{Email: email, Name: name}
	if err := uc.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}

func (uc *TicketUseCase) CreateEvent(ctx context.Context, title string, totalTickets int, price float64) (*domain.Event, error) {
	title = strings.TrimSpace(title)
	if title == "" || totalTickets <= 0 || price < 0 {
		return nil, fmt.Errorf("%w: title, positive total_tickets and non-negative price are required", domain.ErrInvalidInput)
	}

	event := &domain.Event{
		Title:        title,
		TotalTickets: totalTickets,
		TicketsLeft:  totalTickets,
		Price:        price,
	}
	if err := uc.eventRepo.Create(ctx, event); err != nil {
		return nil, err
	}
	return event, nil
}

func (uc *TicketUseCase) GetEvent(ctx context.Context, id int64) (*domain.Event, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", domain.ErrInvalidInput)
	}
	return uc.eventRepo.GetByID(ctx, id)
}
