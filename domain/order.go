package domain

import (
	"errors"
	"strings"
	"time"
)

type OrderStatus string

const (
	OrderStatusPending   OrderStatus = "PENDING"
	OrderStatusConfirmed OrderStatus = "CONFIRMED"
	OrderStatusCompleted OrderStatus = "COMPLETED"
)

var (
	ErrNilOrder             = errors.New("order is nil")
	ErrOrderNotConfirmed    = errors.New("order is not confirmed")
	ErrEmptyCustomerID      = errors.New("customer id cannot be empty")
	ErrSameCustomerTransfer = errors.New("source and destination customer ids must differ")
)

type Order struct {
	ID         string
	CustomerID string
	TotalCents int64
	Status     OrderStatus
}

type AuditLog struct {
	OrderID        string
	FromCustomerID string
	ToCustomerID   string
	Event          string
	AmountCents    int64
	CreatedAt      time.Time
}

func (o *Order) Complete() error {
	if o == nil {
		return ErrNilOrder
	}

	if o.Status != OrderStatusConfirmed {
		return ErrOrderNotConfirmed
	}

	o.Status = OrderStatusCompleted
	return nil
}

func (o *Order) TransferTo(newCustomerID string) error {
	if o == nil {
		return ErrNilOrder
	}

	newCustomerID = strings.TrimSpace(newCustomerID)
	if newCustomerID == "" {
		return ErrEmptyCustomerID
	}

	if o.CustomerID == newCustomerID {
		return ErrSameCustomerTransfer
	}

	o.CustomerID = newCustomerID
	return nil
}
