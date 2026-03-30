package transfer_order

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"order-assesments/contracts"
	"order-assesments/domain"
)

var (
	ErrEmptyTransferOrderID     = errors.New("order id cannot be empty")
	ErrEmptyFromCustomerID      = errors.New("from customer id cannot be empty")
	ErrEmptyToCustomerID        = errors.New("to customer id cannot be empty")
	ErrMissingTransferOrderRepo = errors.New("transactional order repository is nil")
)

type Interactor struct {
	repo contracts.TransactionalOrderRepository
}

type Request struct {
	OrderID        string
	FromCustomerID string
	ToCustomerID   string
}

type transferPlan struct {
	order *domain.Order
	audit domain.AuditLog
}

func NewInteractor(repo contracts.TransactionalOrderRepository) *Interactor {
	return &Interactor{repo: repo}
}

func (uc *Interactor) Execute(ctx context.Context, req Request) error {
	if uc == nil || uc.repo == nil {
		return ErrMissingTransferOrderRepo
	}

	// NOTE: This implementation has a small concurrency window between plan building
	// and transaction execution. In production, this should be mitigated with either:
	// - Optimistic locking via a version column (WHERE id = ? AND version = ?)
	// - Conditional update (WHERE id = ? AND customer_id = ?)
	// - Re-reading and validating inside the transaction
	plan, err := uc.buildPlan(ctx, req)
	if err != nil {
		return err
	}

	return uc.repo.RunInTransaction(ctx, func(ctx context.Context, repo contracts.OrderRepository) error {
		if err := repo.Update(ctx, plan.order); err != nil {
			return fmt.Errorf("update order %q: %w", plan.order.ID, err)
		}

		if err := repo.CreateAuditLog(ctx, plan.audit); err != nil {
			return fmt.Errorf("create audit log for order %q: %w", plan.order.ID, err)
		}

		return nil
	})
}

func (uc *Interactor) buildPlan(ctx context.Context, req Request) (transferPlan, error) {
	req.OrderID = strings.TrimSpace(req.OrderID)
	req.FromCustomerID = strings.TrimSpace(req.FromCustomerID)
	req.ToCustomerID = strings.TrimSpace(req.ToCustomerID)

	switch {
	case req.OrderID == "":
		return transferPlan{}, ErrEmptyTransferOrderID
	case req.FromCustomerID == "":
		return transferPlan{}, ErrEmptyFromCustomerID
	case req.ToCustomerID == "":
		return transferPlan{}, ErrEmptyToCustomerID
	}

	order, err := uc.repo.Retrieve(ctx, req.OrderID)
	if err != nil {
		return transferPlan{}, fmt.Errorf("retrieve order %q: %w", req.OrderID, err)
	}
	if order == nil {
		return transferPlan{}, fmt.Errorf("retrieve order %q: repository returned nil order", req.OrderID)
	}
	if order.CustomerID != req.FromCustomerID {
		return transferPlan{}, fmt.Errorf(
			"order %q belongs to customer %q, not %q",
			order.ID,
			order.CustomerID,
			req.FromCustomerID,
		)
	}

	updatedOrder := *order
	if err := updatedOrder.TransferTo(req.ToCustomerID); err != nil {
		return transferPlan{}, fmt.Errorf("transfer order %q: %w", order.ID, err)
	}

	return transferPlan{
		order: &updatedOrder,
		audit: domain.AuditLog{
			OrderID:        updatedOrder.ID,
			FromCustomerID: req.FromCustomerID,
			ToCustomerID:   req.ToCustomerID,
			Event:          "order_transferred",
			AmountCents:    updatedOrder.TotalCents,
			CreatedAt:      time.Now().UTC(),
		},
	}, nil
}
