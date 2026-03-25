package register_test

import (
	"testing"

	"github.com/jonioliveira/currywurst/internal/register"
)

// BenchmarkPay_ExactPayment measures the hot path where no change is required.
// No inventory is consumed so state is stable across iterations.
func BenchmarkPay_ExactPayment(b *testing.B) {
	r := register.New(0) // inventory irrelevant: changeDue == 0
	inserted := []register.Denomination{register.EUR_1}
	b.ResetTimer()
	for b.Loop() {
		_, _ = r.Pay(100, inserted)
	}
}

// BenchmarkPay_SimpleChange measures a single-coin change transaction.
// Uses 1<<24 inventory so EUR_0_50 (1/op) does not deplete within benchtime.
func BenchmarkPay_SimpleChange(b *testing.B) {
	r := register.New(1 << 24)
	inserted := []register.Denomination{register.EUR_1}
	b.ResetTimer()
	for b.Loop() {
		_, _ = r.Pay(50, inserted)
	}
}

// BenchmarkPay_LargeChange measures the worst-case change path:
// price=1c, inserted=EUR_50 → 4999c change in 11 coins.
//
// Inventory note: greedy uses EUR_20×2 per op (the most-depleted denomination).
// 1<<24 ≈ 16M ensures no depletion within ~2s at ~3µs/op (≈667K ops, needing
// ≈1.3M EUR_20 coins; 16M >> 1.3M).
func BenchmarkPay_LargeChange(b *testing.B) {
	r := register.New(1 << 24)
	inserted := []register.Denomination{register.EUR_50}
	b.ResetTimer()
	for b.Loop() {
		_, _ = r.Pay(1, inserted)
	}
}

// BenchmarkPay_Parallel measures throughput under concurrent access,
// simulating multiple terminals hitting the same register.
// Run with: go test -bench=BenchmarkPay_Parallel -cpu=1,2,4,8
func BenchmarkPay_Parallel(b *testing.B) {
	r := register.New(1 << 24)
	inserted := []register.Denomination{register.EUR_1}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, _ = r.Pay(50, inserted)
		}
	})
}

// BenchmarkPay_Parallel_LargeChange measures lock contention when each
// transaction requires a non-trivial change computation.
func BenchmarkPay_Parallel_LargeChange(b *testing.B) {
	r := register.New(1 << 24)
	inserted := []register.Denomination{register.EUR_50}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, _ = r.Pay(1, inserted)
		}
	})
}
