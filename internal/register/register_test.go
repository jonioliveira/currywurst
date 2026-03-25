package register_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/jonioliveira/currywurst/internal/register"
)

// sum returns the total value in cents of a slice of denominations.
func sum(coins []register.Denomination) int {
	total := 0
	for _, c := range coins {
		v, _ := register.Value(c)
		total += v
	}
	return total
}

// totalInventory returns the total cents held in an inventory snapshot.
func totalInventory(inv map[register.Denomination]int) int {
	total := 0
	for d, count := range inv {
		v, _ := register.Value(d)
		total += v * count
	}
	return total
}

func TestPay_ExactPayment(t *testing.T) {
	r := register.New(10)
	res, err := r.Pay(100, []register.Denomination{register.EUR_1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Change) != 0 {
		t.Fatalf("expected no change, got %v", res.Change)
	}
}

func TestPay_SingleCoinChange(t *testing.T) {
	r := register.New(10)
	// inserted €1, price 50c → change 50c
	res, err := r.Pay(50, []register.Denomination{register.EUR_1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Change) != 1 || res.Change[0] != register.EUR_0_50 {
		t.Fatalf("expected [EUR_0_50], got %v", res.Change)
	}
}

func TestPay_MultiCoinChange(t *testing.T) {
	r := register.New(10)
	// inserted €2, price €0.30 → change €1.70 = EUR_1 + EUR_0_50 + EUR_0_20
	res, err := r.Pay(30, []register.Denomination{register.EUR_2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum(res.Change) != 170 {
		t.Fatalf("expected change summing to 170c, got %v (sum=%d)", res.Change, sum(res.Change))
	}
}

func TestPay_FreeItem(t *testing.T) {
	r := register.New(10)
	// price=0, inserted EUR_1 → all coins returned as change
	res, err := r.Pay(0, []register.Denomination{register.EUR_1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum(res.Change) != 100 {
		t.Fatalf("expected change=100c, got %v", res.Change)
	}
}

func TestPay_ZeroInserted_ZeroPrice(t *testing.T) {
	r := register.New(10)
	res, err := r.Pay(0, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Change) != 0 {
		t.Fatalf("expected empty change, got %v", res.Change)
	}
}

func TestPay_ChangeIsNeverNil(t *testing.T) {
	r := register.New(10)
	res, err := r.Pay(100, []register.Denomination{register.EUR_1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Change == nil {
		t.Fatal("ChangeResult.Change must be a non-nil slice, got nil")
	}
}

func TestPay_InsufficientPayment(t *testing.T) {
	r := register.New(10)
	_, err := r.Pay(200, []register.Denomination{register.EUR_1})
	if !errors.Is(err, register.ErrInsufficientPayment) {
		t.Fatalf("expected ErrInsufficientPayment, got %v", err)
	}
}

func TestPay_NegativePrice(t *testing.T) {
	r := register.New(10)
	_, err := r.Pay(-1, []register.Denomination{register.EUR_1})
	if !errors.Is(err, register.ErrInvalidPrice) {
		t.Fatalf("expected ErrInvalidPrice, got %v", err)
	}
}

func TestPay_UnknownDenomination_SentinelStillWorks(t *testing.T) {
	r := register.New(10)
	_, err := r.Pay(100, []register.Denomination{"EUR_FAKE"})
	if !errors.Is(err, register.ErrUnknownDenomination) {
		t.Fatalf("expected ErrUnknownDenomination via errors.Is, got %v", err)
	}
}

func TestPay_UnknownDenomination_InspectableViaDenomination(t *testing.T) {
	r := register.New(10)
	const bad register.Denomination = "EUR_FAKE"
	_, err := r.Pay(100, []register.Denomination{bad})

	var unkErr *register.UnknownDenominationError
	if !errors.As(err, &unkErr) {
		t.Fatalf("expected *UnknownDenominationError via errors.As, got %T: %v", err, err)
	}
	if unkErr.Denomination != bad {
		t.Fatalf("expected Denomination=%q, got %q", bad, unkErr.Denomination)
	}
}

func TestPay_CannotMakeChange_RegisterEmpty(t *testing.T) {
	r := register.New(0)
	// Register is empty; need 1c change but no coins available.
	_, err := r.Pay(99, []register.Denomination{register.EUR_1})
	if !errors.Is(err, register.ErrCannotMakeChange) {
		t.Fatalf("expected ErrCannotMakeChange, got %v", err)
	}
}

func TestPay_CannotMakeChange_WrongDenominations(t *testing.T) {
	// Register only has €50 notes; need 1c change — impossible.
	r := register.NewFromInventory(map[register.Denomination]int{
		register.EUR_50: 5,
	})
	_, err := r.Pay(99, []register.Denomination{register.EUR_1})
	if !errors.Is(err, register.ErrCannotMakeChange) {
		t.Fatalf("expected ErrCannotMakeChange, got %v", err)
	}
}

// TestPay_BacktrackingRequired exercises a case where greedy (largest-first)
// would get stuck and backtracking is required to find a valid solution.
//
// Setup: need 30c change; register has one 20c coin and two 5c coins.
// Greedy takes the 20c coin, then needs 10c but only has 5c×2 → backtracks,
// finds 20c + 5c + 5c = 30c.
func TestPay_BacktrackingRequired(t *testing.T) {
	r := register.NewFromInventory(map[register.Denomination]int{
		register.EUR_0_20: 1,
		register.EUR_0_10: 0,
		register.EUR_0_05: 2,
	})
	// price=70c, inserted=EUR_1 → changeDue=30c
	res, err := r.Pay(70, []register.Denomination{register.EUR_1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum(res.Change) != 30 {
		t.Fatalf("expected change=30c, got %v (sum=%d)", res.Change, sum(res.Change))
	}
}

// TestPay_GreedyWouldFail covers a case where greedy alone has no solution
// but backtracking finds one.
//
// Need 6c; register has 5c×1 and 2c×3. Greedy takes 5c, then needs 1c
// (unavailable) and fails. Backtracking skips 5c and uses 2c×3.
func TestPay_GreedyWouldFail(t *testing.T) {
	r := register.NewFromInventory(map[register.Denomination]int{
		register.EUR_0_05: 1,
		register.EUR_0_02: 3,
	})
	// price=94c, inserted=EUR_1 → changeDue=6c
	res, err := r.Pay(94, []register.Denomination{register.EUR_1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sum(res.Change) != 6 {
		t.Fatalf("expected change=6c, got %v (sum=%d)", res.Change, sum(res.Change))
	}
}

func TestPay_FailedTransactionDoesNotMutateRegister(t *testing.T) {
	r := register.New(0)
	before := totalInventory(r.Inventory())

	_, _ = r.Pay(99, []register.Denomination{register.EUR_1})

	after := totalInventory(r.Inventory())
	if before != after {
		t.Fatalf("register mutated on failed transaction: before=%d after=%d", before, after)
	}
}

func TestPay_InventoryUpdatedCorrectly(t *testing.T) {
	r := register.New(10)
	invBefore := r.Inventory()

	// price=50c, inserted=EUR_1 → change=EUR_0_50
	_, err := r.Pay(50, []register.Denomination{register.EUR_1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	invAfter := r.Inventory()

	// EUR_1 was inserted: count should increase by 1
	if invAfter[register.EUR_1] != invBefore[register.EUR_1]+1 {
		t.Errorf("EUR_1 count: want %d, got %d", invBefore[register.EUR_1]+1, invAfter[register.EUR_1])
	}
	// EUR_0_50 was given as change: count should decrease by 1
	if invAfter[register.EUR_0_50] != invBefore[register.EUR_0_50]-1 {
		t.Errorf("EUR_0_50 count: want %d, got %d", invBefore[register.EUR_0_50]-1, invAfter[register.EUR_0_50])
	}
}

func TestPay_MinimumCoins(t *testing.T) {
	r := register.New(10)
	// price=0c, inserted=EUR_0_50+EUR_0_20+EUR_0_20+EUR_0_10 = 100c
	// changeDue=100c; minimum is 1 coin (EUR_1)
	res, err := r.Pay(0, []register.Denomination{
		register.EUR_0_50,
		register.EUR_0_20,
		register.EUR_0_20,
		register.EUR_0_10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Change) != 1 || res.Change[0] != register.EUR_1 {
		t.Fatalf("expected [EUR_1] (1 coin), got %v", res.Change)
	}
}

// --- Part 2: Concurrency ---

// TestPay_ConcurrentNeverNegative fires many goroutines against a shared register
// and asserts the inventory never goes negative. Run with -race to confirm no
// data races.
func TestPay_ConcurrentNeverNegative(t *testing.T) {
	const goroutines = 100
	r := register.New(10)

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			_, err := r.Pay(50, []register.Denomination{register.EUR_1})
			if err != nil && !errors.Is(err, register.ErrCannotMakeChange) {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	wg.Wait()

	inv := r.Inventory()
	for d, count := range inv {
		if count < 0 {
			t.Errorf("denomination %s went negative: %d", d, count)
		}
	}
}

// TestPay_ConcurrentMoneyConservation verifies that no money is created or
// destroyed under concurrent access. Before all transactions: register holds
// initialValue. After: register + all change returned == initialValue + all
// inserted. We approximate this by checking that successful transactions are
// internally consistent.
func TestPay_ConcurrentMoneyConservation(t *testing.T) {
	const goroutines = 50
	r := register.New(10)
	initialValue := totalInventory(r.Inventory())

	type txRecord struct {
		inserted int
		change   int
	}
	records := make(chan txRecord, goroutines)

	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			inserted := []register.Denomination{register.EUR_2}
			payRes, err := r.Pay(150, inserted)
			if err != nil {
				records <- txRecord{0, 0}
				return
			}
			records <- txRecord{inserted: sum(inserted), change: sum(payRes.Change)}
		})
	}

	wg.Wait()
	close(records)

	finalValue := totalInventory(r.Inventory())
	netFlow := 0
	for rec := range records {
		// Each successful transaction: register gains (inserted - change)
		netFlow += rec.inserted - rec.change
	}

	if finalValue != initialValue+netFlow {
		t.Errorf("money not conserved: initial=%d final=%d netFlow=%d",
			initialValue, finalValue, netFlow)
	}
}
