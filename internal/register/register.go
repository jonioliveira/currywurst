package register

import (
	"errors"
	"maps"
	"sync"
)

var (
	ErrInvalidPrice        = errors.New("price must be non-negative")
	ErrUnknownDenomination = errors.New("unknown denomination")
	ErrInsufficientPayment = errors.New("insufficient payment")
	ErrCannotMakeChange    = errors.New("cannot make change with available denominations")
)

// UnknownDenominationError is returned when an inserted coin is not a recognised
// EUR denomination. Callers can inspect the offending value via errors.As without
// parsing the error string.
type UnknownDenominationError struct {
	Denomination Denomination
}

func (e *UnknownDenominationError) Error() string {
	return "unknown denomination: " + string(e.Denomination)
}

// Unwrap returns the sentinel so errors.Is(err, ErrUnknownDenomination) continues
// to work alongside errors.As.
func (e *UnknownDenominationError) Unwrap() error {
	return ErrUnknownDenomination
}

// ChangeResult holds the outcome of a successful Pay call. It is a struct rather
// than a bare slice so the return type can grow (e.g. transaction ID, change total)
// without breaking callers.
type ChangeResult struct {
	Change []Denomination
}

// Register is a thread-safe cash register that holds an inventory of denominations.
//
// Concurrency strategy: a sync.RWMutex guards all state. Pay acquires the write
// lock for the full operation — snapshot, change computation, and commit — so no
// two transactions can race on inventory. Inventory holds the read lock, allowing
// concurrent reads without blocking each other. This is intentionally
// coarse-grained: a cash register is not a high-throughput system, and a
// finer-grained approach (e.g. optimistic concurrency with re-validation) would
// add complexity without measurable benefit. The write lock ensures the register
// can never go negative, lose money, or duplicate money regardless of how many
// terminals call Pay concurrently.
type Register struct {
	mu        sync.RWMutex
	inventory map[Denomination]int
}

// New returns a Register pre-loaded with initialCount of every denomination.
// Part 2 initial state: New(10).
func New(initialCount int) *Register {
	inv := make(map[Denomination]int, len(denomsSorted))
	for _, d := range denomsSorted {
		inv[d] = initialCount
	}
	return &Register{inventory: inv}
}

// Pay processes a payment of priceCents cents.
//
// inserted is the set of coins/notes the customer provides. On success Pay returns
// a ChangeResult and updates the register atomically. On any error the register is
// left unchanged.
//
// Assumptions:
//   - priceCents == 0 is valid (free item); all inserted coins are returned as change.
//   - Inserted coins enter the register pool before change is computed. This matches
//     real-world register behaviour and maximises the denominations available for
//     making change (e.g. a customer inserting a €1 coin can receive it back as
//     change if that's the only way to give exact change).
//   - If exact change cannot be made the transaction is rejected in full; no coins
//     change hands.
//   - ChangeResult.Change is always a non-nil slice, ordered largest-denomination first.
func (r *Register) Pay(priceCents int, inserted []Denomination) (ChangeResult, error) {
	if priceCents < 0 {
		return ChangeResult{}, ErrInvalidPrice
	}

	// Validate and sum inserted coins before acquiring the lock — no need to hold
	// the lock during pure validation.
	insertedTotal := 0
	for _, d := range inserted {
		v, ok := denomValue[d]
		if !ok {
			return ChangeResult{}, &UnknownDenominationError{Denomination: d}
		}
		insertedTotal += v
	}

	if insertedTotal < priceCents {
		return ChangeResult{}, ErrInsufficientPayment
	}

	changeDue := insertedTotal - priceCents

	r.mu.Lock()
	defer r.mu.Unlock()

	// Build a working copy of the inventory that includes the inserted coins.
	// makeChange operates on this copy so that backtracking does not touch
	// the real inventory.
	work := maps.Clone(r.inventory)
	for _, d := range inserted {
		work[d]++
	}

	change := []Denomination{}
	if changeDue > 0 {
		var ok bool
		change, ok = makeChange(changeDue, work)
		if !ok {
			return ChangeResult{}, ErrCannotMakeChange
		}
	}

	// Commit: inserted coins in, change coins out.
	for _, d := range inserted {
		r.inventory[d]++
	}
	for _, d := range change {
		r.inventory[d]--
	}

	return ChangeResult{Change: change}, nil
}

// Inventory returns a snapshot of the current register contents.
// Intended for observability and testing; not part of the payment API.
func (r *Register) Inventory() map[Denomination]int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return maps.Clone(r.inventory)
}

// makeChange fills coins with the minimum set of denominations from inv that sum
// to amount. It iterates denomsSorted[idx:] in descending value order and tries
// each denomination before moving to smaller ones, so the first solution found
// uses the fewest coins (greedy ordering + backtracking on failure).
//
// inv is modified in place during the search and restored on backtrack, so the
// caller must pass a copy of the real inventory.
//
// Algorithm: depth-first search over denominations. At each level we try the
// current denomination (if available and not too large), recurse, and backtrack
// if the branch fails. Passing index i (not i+1) to the recursive call allows
// reusing the same denomination multiple times.
func makeChange(amount int, inv map[Denomination]int) ([]Denomination, bool) {
	coins := make([]Denomination, 0, len(denomsSorted))
	var rec func(int, int) bool
	rec = func(remaining int, idx int) bool {
		if remaining == 0 {
			return true
		}
		for i := idx; i < len(denomsSorted); i++ {
			d := denomsSorted[i]
			v := denomValue[d]
			if v > remaining || inv[d] == 0 {
				continue
			}
			inv[d]--
			coins = append(coins, d)
			if rec(remaining-v, i) {
				return true
			}
			inv[d]++
			coins = coins[:len(coins)-1]
		}
		return false
	}
	if rec(amount, 0) {
		return coins, true
	}
	return nil, false
}
