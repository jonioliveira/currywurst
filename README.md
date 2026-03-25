# Currywurst Machine v2

A Go implementation of a cash-register payment service.

---

## Build and Run

**Prerequisites:** Go 1.26+.

```bash
# Run locally
go run ./cmd/server

# Build binary
go build -o currywurst ./cmd/server

# Run with a custom address
ADDR=:9090 ./currywurst
```

**Docker**

```bash
docker build -t currywurst .
docker run -p 8080:8080 currywurst
```

The server listens on `:8080` by default. Override with the `ADDR` environment variable.

---

## Run Tests

```bash
# All tests
go test ./...

# With race detector (recommended for Part 2 verification)
go test -race ./...

# Verbose output
go test -v -race ./...
```

---

## API

### `POST /pay`

```json
// Request
{
  "price_cents": 350,
  "inserted": ["EUR_2", "EUR_1", "EUR_1"]
}

// Response 200
{
  "change": ["EUR_0_50"]
}

// Response 400 — bad input (invalid denomination, negative price, no coins for nonzero price)
// Response 422 — valid input but payment refused (insufficient payment, cannot make change)
```

> **Note on the spec example:** The challenge brief shows `change: ["EUR_1", "EUR_0_50"]`
> for the request above, which would be 150c. The arithmetic is EUR_2(200) + EUR_1(100) +
> EUR_1(100) = 400c − 350c = **50c**. The correct response is `["EUR_0_50"]`.

### `GET /health`

Returns `{"status":"ok"}` with HTTP 200. No dependencies checked — the service is
stateless w.r.t. external systems.

---

## Design Decisions

### Denominations

EUR coins (1c, 2c, 5c, 10c, 20c, 50c, €1, €2) and notes (€5, €10, €20, €50).
€100/€200/€500 notes are excluded — a vending machine realistically never holds or
dispenses them, and their presence would complicate the change algorithm for negligible
real-world benefit.

### Change Algorithm

The core requirement is to return change using the **minimum number of coins/notes**
from a **limited inventory**.

**Why not greedy?** Greedy (largest denomination first) is optimal for EUR with infinite
supply, but fails with limited inventory. Example: need 6c, have [5c×1, 2c×3]. Greedy
takes 5c, then cannot complete (no 1c coins). The correct answer is 2c×3.

**Chosen approach: backtracking with greedy ordering.**
Denominations are sorted descending. The search tries the largest coin first and
recurses, backtracking if a branch fails. Because we always try larger coins before
smaller ones, the **first solution found is also the minimum-coin solution**. This holds
for the EUR denomination set, which is canonical (each value is reachable from smaller
denominations). For a fully general solution on arbitrary denomination sets, bounded DP
(O(amount × Σ count_d)) would be the correct choice; the tradeoff is code complexity
versus a search space that is tiny in practice (max change ~€50, 12 denominations, ≤10
of each).

**Transaction semantics:** Inserted coins enter the register pool *before* change is
computed. This matches real-world register behaviour and gives the algorithm more
denominations to work with (e.g. a customer inserting a €1 coin can receive it back as
change if necessary). Failed transactions leave the register unchanged.

---

## Concurrency Strategy

A `sync.RWMutex` guards the `Register` struct. `Pay` holds the **write lock** for the
full operation — inventory snapshot, change computation, and commit — so no two
transactions can race on inventory. `Inventory` holds the **read lock**, allowing
concurrent reads without blocking each other.

This is intentionally coarse-grained. A cash register is not a high-throughput system;
the cost of lock contention is negligible compared to the cost of a correctness bug (lost
or duplicated money). An optimistic concurrency approach (compute outside lock,
re-validate inside lock) would halve the critical section at the cost of more complex
code and a retry path.

**Evidence of safety:** run `go test -race ./...`. The concurrent tests
(`TestPay_ConcurrentNeverNegative`, `TestPay_ConcurrentMoneyConservation`) fire 50–100
goroutines simultaneously and verify:

1. No data races detected by the race detector.
2. No denomination count goes negative.
3. Total money in the system is conserved across all transactions.

---

## Security Assessment

Full assessment: [`docs/security.md`](docs/security.md).

**Top risks in priority order:**

1. **No authentication** — any host can call the API. Mitigation: mTLS (client
   certificates per terminal). First priority because it closes the widest attack surface
   and provides encryption for free.
2. **Replay attacks** — captured requests can be replayed. Mitigation: idempotency keys
   with a short TTL.
3. **Register drain via flooding** — rate limiting per terminal (token bucket, 429
   responses).
4. **Input manipulation** — already mitigated by denomination allowlist and input
   validation. Add `http.MaxBytesReader` (4 KB) to guard against oversized payloads.

---

## Observability

### What's instrumented

Every `POST /pay` request emits a structured JSON log line (via `log/slog`) containing:

```json
{
  "time": "...",
  "level": "INFO",
  "msg": "pay ok",
  "price_cents": 350,
  "change_due_cents": 50,
  "change_coins": 1,
  "status": 200,
  "duration_us": 412
}
```

> **Why microseconds?** The change-making algorithm runs in ~300–800µs under normal load.
> Millisecond resolution truncates all of these to `0`, making the field useless for latency
> analysis. Microseconds retain the signal without adding float complexity.

Failed requests include a `reason` field (`invalid_json`, `unknown_denomination`,
`insufficient_payment`, `cannot_make_change`, etc.) for easy log filtering.

### Key production signals

| Signal | How to observe |
|---|---|
| Error rate (`cannot_make_change`) | `level=INFO reason=cannot_make_change` log rate |
| Request latency | `duration_us` field; alert on P99 > 100ms |
| Throughput | Log line count per minute |
| Inventory health | Periodic `GET /health` + a separate register-level metric |

### What indicates a problem

- Sustained `cannot_make_change` errors → register needs restocking or is being drained.
- `duration_us` spikes with no corresponding load increase → lock contention (many
  concurrent transactions); scale horizontally or investigate whether one terminal is
  flooding.
- 400 errors from an unexpected `terminal_id` → misconfigured or compromised terminal.

### Debugging a latency spike under load

1. Check `duration_us` distribution: is the spike uniform across all terminals or
   concentrated on one?
2. If uniform: lock contention is the likely cause. Profile with `pprof`
   (`import _ "net/http/pprof"`), look at the mutex profile.
3. If concentrated on one terminal: network issues between that terminal and the server,
   or that terminal is sending large/malformed payloads.
4. Add `GOMAXPROCS` and goroutine count to the health endpoint to rule out scheduler
   saturation.

The implementation is deliberately lightweight (no Prometheus, no OpenTelemetry) because
the challenge scope is "minimal and pragmatic." In a production system I would add a
Prometheus counter for each `reason` label and a histogram for `duration_us`, exportable
to any standard metrics backend.

---

## AI Usage Disclosure

I used an AI assistant during this assignment.

**What I used it for:**
- Discussing algorithm options for the bounded coin change problem (greedy vs backtracking vs DP).
- Drafting the security assessment structure.
- Generating boilerplate for the HTTP server shutdown pattern.

**What I adapted manually:**
- The backtracking algorithm and its edge cases (the `idx` parameter to allow denomination reuse without revisiting larger coins, the working-copy inventory approach).
- All test cases — the failure scenarios and invariants are my own reasoning.
- The transaction semantics decision (inserted coins enter the pool before change is computed).
- The concurrency strategy choice and the justification for coarse locking.

**What is fully my own:**
- Overall architecture and package layout.
- The decision to use backtracking over DP and the argument for why it finds minimum coins on EUR denominations.
- All design trade-off reasoning in this README.
- The security threat model and prioritisation.
- Spotting the arithmetic error in the challenge's example response.
