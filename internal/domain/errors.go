package domain

import "errors"

var (
	ErrNotFound          = errors.New("resource not found")
	ErrInvalidInput      = errors.New("invalid input")
	ErrAlreadyExists     = errors.New("resource already exists")
	ErrNoTicketsLeft     = errors.New("no tickets left for this event")
	ErrTicketAlreadyPaid = errors.New("ticket is already purchased")
)
