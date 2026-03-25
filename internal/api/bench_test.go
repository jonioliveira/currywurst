package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/jonioliveira/currywurst/internal/api"
	"github.com/jonioliveira/currywurst/internal/register"
)

var (
	payExact, _  = json.Marshal(map[string]any{"price_cents": 100, "inserted": []string{"EUR_1"}})
	payChange, _ = json.Marshal(map[string]any{"price_cents": 50, "inserted": []string{"EUR_1"}})
)

// BenchmarkHandler_ExactPayment measures the full HTTP stack for a no-change request.
func BenchmarkHandler_ExactPayment(b *testing.B) {
	reg := register.New(1 << 20)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := api.Handler(reg, logger)

	b.ResetTimer()
	for b.Loop() {
		req := httptest.NewRequest("POST", "/pay", bytes.NewReader(payExact))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
	}
}

// BenchmarkHandler_WithChange measures the full HTTP stack including change computation.
func BenchmarkHandler_WithChange(b *testing.B) {
	reg := register.New(1 << 20)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := api.Handler(reg, logger)

	b.ResetTimer()
	for b.Loop() {
		req := httptest.NewRequest("POST", "/pay", bytes.NewReader(payChange))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
	}
}

// BenchmarkHandler_Parallel measures handler throughput under concurrent load.
func BenchmarkHandler_Parallel(b *testing.B) {
	reg := register.New(1 << 20)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := api.Handler(reg, logger)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			req := httptest.NewRequest("POST", "/pay", bytes.NewReader(payChange))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
		}
	})
}
