package contracts

import (
	"context"

	"order-assesments/domain"
)

type OrderRepository interface {
	Retrieve(ctx context.Context, id string) (*domain.Order, error)
	Update(ctx context.Context, order *domain.Order) error
	CreateAuditLog(ctx context.Context, entry domain.AuditLog) error
}

type TransactionalOrderRepository interface {
	OrderRepository
	RunInTransaction(ctx context.Context, fn func(ctx context.Context, repo OrderRepository) error) error
}
