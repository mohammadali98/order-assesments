# Q1: In `bulk_complete`, multiple goroutines write to `lastErr`. What specific bug can occur?

The bug is more severe than "the last write wins."

In Go, an interface value is not a single machine word. It is effectively two words: one points to the concrete type metadata and one points to the underlying data. Writing an `error` interface from multiple goroutines without synchronization means those two words can be written concurrently and observed in a mixed state.

That produces a torn interface write. One goroutine may publish the type word for error A while another publishes the data word for error B. The reader can then observe an `error` value whose type pointer and data pointer do not belong together.

Concrete outcomes:

- `lastErr` may point to nonsense and panic when code later calls `lastErr.Error()`.
- The runtime may report an impossible type assertion failure or memory fault.
- The value may print a bogus error that never actually existed.
- Even when it does not tear, earlier failures are silently overwritten, so diagnostics are incomplete.

So the specific bug is a data race on an interface value that can create an invalid `error`, not just a dropped error.

# Q2: In `transfer_order`, if `Update` succeeds but `CreateAuditLog` fails, what is the DB state? How do you fix it using the Plan pattern?

The database is partially committed:

- The order row has already been updated.
- The audit log row is missing.

That means the externally visible business state changed, but the write that should explain and prove that change never happened. Any reconciliation, support investigation, fraud review, or event replay based on audit logs is now working from incomplete data.

The fix is to separate the work into two phases:

1. Plan phase, outside the transaction:
   - Load the current order state.
   - Validate the request.
   - Derive the exact changes that should happen.
   - Build an immutable plan object containing the updated order data and the audit log entry that must be inserted.

2. Execute phase, inside one transaction:
   - Call `Update` using the transaction-bound repository.
   - Call `CreateAuditLog` using the same transaction-bound repository.
   - Commit only if both succeed.
   - Roll back the whole transaction if either step fails.

That is exactly what `RunInTransaction` is for. The plan contains the intended state transition; the transaction makes the transition atomic.

One tradeoff remains: if the plan is built before the transaction starts, there is a small stale-read window where another writer could modify the same order before execution. In production, that should be mitigated with optimistic locking, a conditional update such as `WHERE id = ? AND customer_id = ?`, or by re-reading and validating inside the transaction.

Pseudocode:

```go
plan, err := uc.buildPlan(ctx, req)
if err != nil {
    return err
}

return uc.repo.RunInTransaction(ctx, func(ctx context.Context, repo contracts.OrderRepository) error {
    if err := repo.Update(ctx, plan.order); err != nil {
        return err
    }
    if err := repo.CreateAuditLog(ctx, plan.audit); err != nil {
        return err
    }
    return nil
})
```

With this structure, the database ends in one of only two valid states:

- both rows are written, or
- neither write is committed.

# Q3: Why is `Complete` accepting `context.Context` and `*sql.DB` a violation? What is the correct signature?

It is a violation because the domain entity is supposed to model business rules, not infrastructure.

`context.Context` is an application boundary concern. It carries cancellation, timeouts, deadlines, request scoping, and tracing context. Those are important, but they belong in use cases, repositories, handlers, or service boundaries, not in the entity itself.

`*sql.DB` is even more concrete. It ties the domain directly to one storage technology. Once the entity knows about SQL, it is no longer a pure business object; it has become a persistence-aware service in disguise.

This causes several problems:

- The domain can no longer be tested without infrastructure-shaped inputs.
- Business rules and storage behavior become entangled.
- Dependency direction is inverted: inner layers now depend on outer layers.
- Transaction handling becomes confused because entity methods can perform side effects on their own.

The correct signature is:

```go
func (o *Order) Complete() error
```

The flow should be:

1. Repository retrieves `Order`.
2. Domain method `Complete()` validates and mutates in memory.
3. Repository persists the new state.

That keeps the domain pure and makes transactions and persistence explicit in the application layer.

# Q4: `source, _ := uc.repo.Retrieve(ctx, req.FromCustomerID)` — besides nil pointer, what else could go wrong?

Ignoring the error destroys the meaning of the returned value.

Even if `source` is non-nil, the ignored error could indicate:

- `sql.ErrNoRows`: the source record does not exist.
- `context.DeadlineExceeded` or `context.Canceled`: the read did not complete successfully.
- a network, connection-pool, or transaction error: the repository could not guarantee the returned state is valid.
- a scan or deserialization failure: the object may be incomplete or corrupted.
- a stale-read or isolation-related failure in more advanced repository implementations.

The business consequence is that the code may proceed with a transfer using state it has no right to trust. That can turn an infrastructure failure into a business bug.

Typical failure modes:

- returning "insufficient funds" or "source not found" when the real problem was a transient DB outage.
- applying validation against stale or zero-value data.
- writing follow-up updates or audit rows after a read that actually failed.
- making retries impossible because the original cause was discarded.

So the problem is not just "maybe `source` is nil." It is that the program loses the difference between "valid source state" and "the repository could not provide valid source state." In transactional business logic, that distinction is essential.
