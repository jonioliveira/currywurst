package api_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jonioliveira/currywurst/internal/api"
	"github.com/jonioliveira/currywurst/internal/register"
)

func newTestHandler() http.Handler {
	reg := register.New(10)
	logger := slog.New(slog.NewTextHandler(nil, &slog.HandlerOptions{Level: slog.LevelError}))
	return api.Handler(reg, logger)
}

func post(t *testing.T, h http.Handler, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/pay", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestHandler_Pay_ExactPayment(t *testing.T) {
	h := newTestHandler()
	rr := post(t, h, map[string]any{
		"price_cents": 100,
		"inserted":    []string{"EUR_1"},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("status: want 200, got %d body=%s", rr.Code, rr.Body)
	}
	var resp struct {
		Change []string `json:"change"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Change) != 0 {
		t.Fatalf("expected empty change, got %v", resp.Change)
	}
}

func TestHandler_Pay_WithChange(t *testing.T) {
	h := newTestHandler()
	// Note: the challenge spec shows this example with change=["EUR_1","EUR_0_50"] (150c),
	// but EUR_2+EUR_1+EUR_1 = 400c and price=350c → changeDue=50c. The spec example
	// contains a math error; the correct change is EUR_0_50 (50c).
	rr := post(t, h, map[string]any{
		"price_cents": 350,
		"inserted":    []string{"EUR_2", "EUR_1", "EUR_1"},
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("status: want 200, got %d body=%s", rr.Code, rr.Body)
	}
	var resp struct {
		Change []string `json:"change"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	total := 0
	for _, c := range resp.Change {
		v, _ := register.Value(register.Denomination(c))
		total += v
	}
	// EUR_2(200) + EUR_1(100) + EUR_1(100) = 400c − 350c = 50c change
	if total != 50 {
		t.Fatalf("expected change sum 50c, got %d (%v)", total, resp.Change)
	}
}

func TestHandler_Pay_InvalidJSON(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodPost, "/pay", bytes.NewReader([]byte("not json")))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

func TestHandler_Pay_NegativePrice(t *testing.T) {
	h := newTestHandler()
	rr := post(t, h, map[string]any{"price_cents": -1, "inserted": []string{"EUR_1"}})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

func TestHandler_Pay_NoCoinsPricePosive(t *testing.T) {
	h := newTestHandler()
	rr := post(t, h, map[string]any{"price_cents": 100, "inserted": []string{}})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

func TestHandler_Pay_UnknownDenomination(t *testing.T) {
	h := newTestHandler()
	rr := post(t, h, map[string]any{"price_cents": 100, "inserted": []string{"EUR_FAKE"}})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rr.Code)
	}
}

func TestHandler_Pay_InsufficientPayment(t *testing.T) {
	h := newTestHandler()
	rr := post(t, h, map[string]any{"price_cents": 500, "inserted": []string{"EUR_1"}})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %d", rr.Code)
	}
}

func TestHandler_Pay_CannotMakeChange(t *testing.T) {
	reg := register.New(0) // empty register
	logger := slog.New(slog.NewTextHandler(nil, &slog.HandlerOptions{Level: slog.LevelError}))
	h := api.Handler(reg, logger)
	rr := post(t, h, map[string]any{"price_cents": 50, "inserted": []string{"EUR_1"}})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %d", rr.Code)
	}
}

func TestHandler_Pay_WrongMethod(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/pay", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", rr.Code)
	}
}

func TestHandler_Health(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", rr.Code)
	}
}

func TestHandler_ResponseIsJSON(t *testing.T) {
	h := newTestHandler()
	rr := post(t, h, map[string]any{"price_cents": 100, "inserted": []string{"EUR_1"}})
	ct := rr.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Fatalf("want Content-Type application/json, got %s", ct)
	}
}
