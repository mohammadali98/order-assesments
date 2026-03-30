Line numbers below refer to the reviewed buggy snippets described in the assessment.

Issue 1: Domain Method Depends on `context.Context` and `*sql.DB`

File: `domain/order.go`
Line: 14
Severity: WARNING
Problem: The domain entity method `Complete(ctx context.Context, db *sql.DB)` depends on application and infrastructure types.
Impact: The core business model is now coupled to transport deadlines, cancellation semantics, and a concrete database driver. That breaks dependency direction, makes the domain harder to test, and prevents reuse outside SQL-backed flows.
Fix: Change the signature to `func (o *Order) Complete() error` and move all persistence concerns into a repository or unit-of-work layer.

Issue 2: Domain Entity Performs Persistence

File: `domain/order.go`
Line: 18-26
Severity: WARNING
Problem: `Order.Complete` executes SQL directly instead of only enforcing business rules and mutating in-memory state.
Impact: Domain logic and persistence logic become inseparable. Every caller must drag a database dependency through the domain, which makes transaction orchestration, testing, and alternative storage implementations much harder.
Fix: Keep `Order.Complete` pure and let the use case call `repo.Update(...)` after the domain object has transitioned successfully.

Issue 3: Domain Uses `log.Printf`

File: `domain/order.go`
Line: 22
Severity: WARNING
Problem: The entity writes operational logs directly with the standard logger.
Impact: Domain code gains side effects that are unrelated to the business invariant. Logging strategy, structure, correlation IDs, and sinks can no longer be controlled at the application boundary.
Fix: Remove logging from the entity. If the application wants logs, emit them in the use case or an outer decorator after calling the domain method.

Issue 4: `float64` Is Used for Money

File: `domain/order.go`
Line: 9
Severity: CRITICAL
Problem: Monetary values are modeled as `float64`.
Impact: Binary floating-point cannot represent many decimal values exactly. That causes rounding drift, incorrect equality checks, and eventually broken totals or audit records in financial logic.
Fix: Store money as an integer minor unit such as `int64` cents, or use a dedicated decimal type where exact decimal arithmetic is required.

Issue 5: Missing `errors` Import

File: `domain/order.go`
Line: 4
Severity: CRITICAL
Problem: The file references `errors.New(...)` but does not import the `errors` package.
Impact: The package does not compile, which blocks the build before runtime issues are even reached.
Fix: Add the missing import, then prefer typed package-level sentinel errors for domain failures.

Issue 6: Use Case Depends on a Concrete Repository

File: `usecases/complete_order/interactor.go`
Line: 10-12
Severity: WARNING
Problem: The interactor accepts a concrete repository implementation instead of an interface.
Impact: The use case is tightly coupled to one storage implementation, which makes unit testing awkward and violates dependency inversion. Any alternative implementation now requires modifying use-case code.
Fix: Depend on a small interface such as `contracts.OrderRepository` and inject the concrete SQL repository from composition code.

Issue 7: Repository Leaks `*sql.DB` Through `repo.DB()`

File: `usecases/complete_order/interactor.go`
Line: 20
Severity: WARNING
Problem: The use case asks the repository for its raw database handle and passes that into the domain method.
Impact: Repository abstraction is defeated. The use case can now bypass repository rules, couple itself to SQL, and make transaction boundaries unclear because callers can issue side effects outside the repository contract.
Fix: Remove `DB()` from the repository API entirely. The use case should call domain logic, then call repository methods such as `Update`.

Issue 8: Error Messages Are Vague

File: `usecases/complete_order/interactor.go`
Line: 17-24
Severity: WARNING
Problem: Errors are returned with messages like `failed` or `could not complete order` without the order ID, operation, or wrapped cause.
Impact: Production diagnosis becomes slow because operators cannot tell whether retrieval, validation, or persistence failed, or which order triggered the failure.
Fix: Wrap errors with operation-specific context, for example `fmt.Errorf("persist completed order %q: %w", orderID, err)`.

Issue 9: Shared `lastErr` Has a Data Race

File: `usecases/bulk_complete/interactor.go`
Line: 19
Severity: CRITICAL
Problem: Multiple goroutines assign to the same `lastErr` variable without synchronization.
Impact: This is undefined behavior under Go's memory model. Besides losing earlier errors, interface writes can tear, so the final `error` value may contain mismatched type/data words and panic when inspected.
Fix: Protect shared state with a `sync.Mutex` or channel-based collector. Prefer collecting all failures in a map or slice rather than overwriting a single variable.

Issue 10: Goroutines Are Unbounded

File: `usecases/bulk_complete/interactor.go`
Line: 12-27
Severity: CRITICAL
Problem: The use case starts one goroutine per order with no concurrency limit.
Impact: Large batches can exhaust memory, overwhelm the scheduler, saturate the database connection pool, and create self-inflicted latency spikes or outages.
Fix: Add bounded concurrency, for example a semaphore channel capped at 10 workers.

Issue 11: Transfer Flow Is Not Transactional

File: `usecases/transfer_order/interactor.go`
Line: 17-28
Severity: CRITICAL
Problem: `Update` and `CreateAuditLog` are executed as separate database calls with no transaction.
Impact: If `Update` succeeds and `CreateAuditLog` fails, the database commits the business change without its audit trail. The system is left in an inconsistent state that is hard to detect and repair.
Fix: Build a validated execution plan first, then run `Update` and `CreateAuditLog` inside a single `RunInTransaction(...)` callback so both commit or both roll back.
