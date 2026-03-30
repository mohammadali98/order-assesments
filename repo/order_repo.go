package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"order-assesments/contracts"
	"order-assesments/domain"
)

var errNilDatabase = errors.New("sql database is nil")
var errNilTransaction = errors.New("sql transaction is nil")

// NOTE: This implementation uses ? placeholders (MySQL/SQLite style).
// For PostgreSQL, replace with $1, $2, etc. The placeholder style
// depends on the database driver in use.

type dbRunner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type SQLOrderRepository struct {
	db *sql.DB
}

type txOrderRepo struct {
	tx *sql.Tx
}

var _ contracts.TransactionalOrderRepository = (*SQLOrderRepository)(nil)
var _ contracts.OrderRepository = (*txOrderRepo)(nil)

func NewSQLOrderRepository(db *sql.DB) *SQLOrderRepository {
	return &SQLOrderRepository{db: db}
}

func (r *SQLOrderRepository) Retrieve(ctx context.Context, id string) (*domain.Order, error) {
	if r == nil || r.db == nil {
		return nil, errNilDatabase
	}

	return retrieveOrder(ctx, r.db, id)
}

func (r *SQLOrderRepository) Update(ctx context.Context, order *domain.Order) error {
	if r == nil || r.db == nil {
		return errNilDatabase
	}

	return updateOrder(ctx, r.db, order)
}

func (r *SQLOrderRepository) CreateAuditLog(ctx context.Context, entry domain.AuditLog) error {
	if r == nil || r.db == nil {
		return errNilDatabase
	}

	return createAuditLog(ctx, r.db, entry)
}

func (r *SQLOrderRepository) RunInTransaction(
	ctx context.Context,
	fn func(ctx context.Context, repo contracts.OrderRepository) error,
) error {
	if r == nil || r.db == nil {
		return errNilDatabase
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	txRepo := &txOrderRepo{tx: tx}
	if err := fn(ctx, txRepo); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("rollback transaction: %w", rollbackErr))
		}
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

func (r *txOrderRepo) Retrieve(ctx context.Context, id string) (*domain.Order, error) {
	if r == nil || r.tx == nil {
		return nil, errNilTransaction
	}

	return retrieveOrder(ctx, r.tx, id)
}

func (r *txOrderRepo) Update(ctx context.Context, order *domain.Order) error {
	if r == nil || r.tx == nil {
		return errNilTransaction
	}

	return updateOrder(ctx, r.tx, order)
}

func (r *txOrderRepo) CreateAuditLog(ctx context.Context, entry domain.AuditLog) error {
	if r == nil || r.tx == nil {
		return errNilTransaction
	}

	return createAuditLog(ctx, r.tx, entry)
}

func retrieveOrder(ctx context.Context, runner dbRunner, id string) (*domain.Order, error) {
	row := runner.QueryRowContext(
		ctx,
		`SELECT id, customer_id, total_cents, status FROM orders WHERE id = ?`,
		id,
	)

	var (
		order  domain.Order
		status string
	)

	if err := row.Scan(&order.ID, &order.CustomerID, &order.TotalCents, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("order %q not found: %w", id, err)
		}
		return nil, fmt.Errorf("scan order %q: %w", id, err)
	}

	order.Status = domain.OrderStatus(status)
	return &order, nil
}

func updateOrder(ctx context.Context, runner dbRunner, order *domain.Order) error {
	if order == nil {
		return domain.ErrNilOrder
	}

	result, err := runner.ExecContext(
		ctx,
		`UPDATE orders SET customer_id = ?, total_cents = ?, status = ? WHERE id = ?`,
		order.CustomerID,
		order.TotalCents,
		string(order.Status),
		order.ID,
	)
	if err != nil {
		return fmt.Errorf("exec update for order %q: %w", order.ID, err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected for order %q: %w", order.ID, err)
	}
	if rowsAffected == 0 {
		return fmt.Errorf("update order %q: no rows affected", order.ID)
	}

	return nil
}

func createAuditLog(ctx context.Context, runner dbRunner, entry domain.AuditLog) error {
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}

	_, err := runner.ExecContext(
		ctx,
		`INSERT INTO order_audit_logs (order_id, from_customer_id, to_customer_id, event, amount_cents, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		entry.OrderID,
		entry.FromCustomerID,
		entry.ToCustomerID,
		entry.Event,
		entry.AmountCents,
		entry.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert audit log for order %q: %w", entry.OrderID, err)
	}

	return nil
}
