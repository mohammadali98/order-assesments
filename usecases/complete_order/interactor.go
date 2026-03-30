package complete_order

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"order-assesments/contracts"
	"order-assesments/domain"
)

var (
	ErrEmptyOrderID     = errors.New("order id cannot be empty")
	ErrMissingOrderRepo = errors.New("order repository is nil")
)

type Interactor struct {
	repo contracts.OrderRepository
}

type Request struct {
	OrderID string
}

func NewInteractor(repo contracts.OrderRepository) *Interactor {
	return &Interactor{repo: repo}
}

func (uc *Interactor) Execute(ctx context.Context, req Request) (*domain.Order, error) {
	if uc == nil || uc.repo == nil {
		return nil, ErrMissingOrderRepo
	}

	req.OrderID = strings.TrimSpace(req.OrderID)
	if req.OrderID == "" {
		return nil, ErrEmptyOrderID
	}

	order, err := uc.repo.Retrieve(ctx, req.OrderID)
	if err != nil {
		return nil, fmt.Errorf("retrieve order %q: %w", req.OrderID, err)
	}
	if order == nil {
		return nil, fmt.Errorf("retrieve order %q: repository returned nil order", req.OrderID)
	}

	if err := order.Complete(); err != nil {
		return nil, fmt.Errorf("complete order %q: %w", req.OrderID, err)
	}

	if err := uc.repo.Update(ctx, order); err != nil {
		return nil, fmt.Errorf("persist completed order %q: %w", req.OrderID, err)
	}

	return order, nil
}
