package bulk_complete

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"order-assesments/contracts"
	completeorder "order-assesments/usecases/complete_order"
)

const defaultMaxConcurrency = 10

type Interactor struct {
	complete      *completeorder.Interactor
	maxConcurrent int
}

type Request struct {
	OrderIDs []string
}

type BulkError struct {
	Failures map[string]error
}

func (e BulkError) Error() string {
	orderIDs := make([]string, 0, len(e.Failures))
	for id := range e.Failures {
		orderIDs = append(orderIDs, id)
	}
	sort.Strings(orderIDs)

	messages := make([]string, 0, len(orderIDs))
	for _, id := range orderIDs {
		if err := e.Failures[id]; err != nil {
			messages = append(messages, fmt.Sprintf("%s: %s", id, err.Error()))
			continue
		}
		messages = append(messages, fmt.Sprintf("%s: unknown error", id))
	}

	return fmt.Sprintf("%d order(s) failed: %s", len(orderIDs), strings.Join(messages, "; "))
}

func NewInteractor(repo contracts.OrderRepository) *Interactor {
	return &Interactor{
		complete:      completeorder.NewInteractor(repo),
		maxConcurrent: defaultMaxConcurrency,
	}
}

func (uc *Interactor) Execute(ctx context.Context, req Request) error {
	if uc == nil || uc.complete == nil {
		return completeorder.ErrMissingOrderRepo
	}

	if len(req.OrderIDs) == 0 {
		return nil
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs = make(map[string]error)
	)

	sem := make(chan struct{}, uc.maxConcurrent)

	for _, orderID := range req.OrderIDs {
		orderID := orderID

		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			mu.Lock()
			errs[orderID] = ctx.Err()
			mu.Unlock()
			continue
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				<-sem
			}()

			if _, err := uc.complete.Execute(ctx, completeorder.Request{OrderID: orderID}); err != nil {
				mu.Lock()
				errs[orderID] = err
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	if len(errs) > 0 {
		return BulkError{Failures: errs}
	}

	return nil
}
