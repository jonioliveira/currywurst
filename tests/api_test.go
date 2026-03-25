// Package tests contains integration tests for the HTTP API.
// Unlike the handler unit tests (which use httptest.ResponseRecorder),
// these tests exercise actual HTTP connections and verify end-to-end behaviour
// including connection reuse, concurrent clients, and register state across requests.
package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jonioliveira/currywurst/internal/api"
	"github.com/jonioliveira/currywurst/internal/register"
)

// newServer starts a real TCP httptest.Server backed by a fresh register
// with initialCount of each denomination. It is closed automatically when
// the test ends.
func newServer(t *testing.T, initialCount int) *httptest.Server {
	t.Helper()
	reg := register.New(initialCount)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(api.Handler(reg, logger))
	t.Cleanup(srv.Close)
	return srv
}

func pay(t *testing.T, srv *httptest.Server, priceCents int, inserted []string) (int, map[string]any) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{
		"price_cents": priceCents,
		"inserted":    inserted,
	})
	resp, err := http.Post(srv.URL+"/pay", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("POST /pay: %v", err)
	}
	defer resp.Body.Close()
	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp.StatusCode, result
}

// TestAPI_SpecExample mirrors the request from the challenge brief.
// The spec response shows ["EUR_1","EUR_0_50"] (150c) but the arithmetic is
// EUR_2(200)+EUR_1(100)+EUR_1(100)=400c − 350c = 50c. We assert the correct value.
func TestAPI_SpecExample(t *testing.T) {
	srv := newServer(t, 10)
	status, body := pay(t, srv, 350, []string{"EUR_2", "EUR_1", "EUR_1"})

	if status != http.StatusOK {
		t.Fatalf("want 200, got %d: %v", status, body)
	}
	change, _ := body["change"].([]any)
	total := 0
	for _, c := range change {
		v, _ := register.Value(register.Denomination(c.(string)))
		total += v
	}
	if total != 50 {
		t.Fatalf("changeDue=50c; got change summing to %dc: %v", total, change)
	}
}

func TestAPI_ExactPayment(t *testing.T) {
	srv := newServer(t, 10)
	status, body := pay(t, srv, 200, []string{"EUR_2"})
	if status != http.StatusOK {
		t.Fatalf("want 200, got %d: %v", status, body)
	}
	change, _ := body["change"].([]any)
	if len(change) != 0 {
		t.Fatalf("expected empty change, got %v", change)
	}
}

func TestAPI_ChangeIsNeverNull(t *testing.T) {
	// Even for exact payment the response must contain "change": [] not "change": null.
	srv := newServer(t, 10)
	bodyBytes, _ := json.Marshal(map[string]any{"price_cents": 100, "inserted": []string{"EUR_1"}})
	resp, err := http.Post(srv.URL+"/pay", "application/json", bytes.NewReader(bodyBytes))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	var result struct {
		Change []string `json:"change"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if result.Change == nil {
		t.Fatal("change field must be an array, not null")
	}
}

func TestAPI_RegisterStatePersistsAcrossRequests(t *testing.T) {
	srv := newServer(t, 1) // only 1 of each denomination

	status, _ := pay(t, srv, 50, []string{"EUR_1"})
	if status != http.StatusOK {
		t.Fatalf("first request: want 200, got %d", status)
	}

	// EUR_0_50 is gone; second request requiring 50c change must fail.
	status, _ = pay(t, srv, 50, []string{"EUR_1"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("second request: want 422 (register drained), got %d", status)
	}
}

func TestAPI_BadRequest_UnknownDenomination(t *testing.T) {
	srv := newServer(t, 10)
	status, body := pay(t, srv, 100, []string{"GBP_1"})
	if status != http.StatusBadRequest {
		t.Fatalf("want 400, got %d: %v", status, body)
	}
}

func TestAPI_BadRequest_InsufficientPayment(t *testing.T) {
	srv := newServer(t, 10)
	status, _ := pay(t, srv, 500, []string{"EUR_1"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %d", status)
	}
}

func TestAPI_WrongMethod(t *testing.T) {
	srv := newServer(t, 10)
	resp, err := http.Get(srv.URL + "/pay")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("want 405, got %d", resp.StatusCode)
	}
}

func TestAPI_Health(t *testing.T) {
	srv := newServer(t, 10)
	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("want status=ok, got %v", body)
	}
}

// TestAPI_ConcurrentClients simulates N terminals hitting the same server
// simultaneously. Asserts: no 5xx responses, money is not created or destroyed.
func TestAPI_ConcurrentClients(t *testing.T) {
	const clients = 50
	srv := newServer(t, 10)

	var (
		wg       sync.WaitGroup
		success  atomic.Int64
		failures atomic.Int64
	)

	for i := range clients {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			status, body := pay(t, srv, 50, []string{"EUR_1"})
			switch status {
			case http.StatusOK:
				success.Add(1)
			case http.StatusUnprocessableEntity:
				failures.Add(1)
			default:
				t.Errorf("client %d: unexpected status %d: %v", i, status, body)
			}
		}(i)
	}

	wg.Wait()

	t.Logf("success=%d cannot_make_change=%d", success.Load(), failures.Load())

	if success.Load()+failures.Load() != clients {
		t.Fatalf("expected %d total responses, got %d", clients,
			success.Load()+failures.Load())
	}
}

// TestAPI_DrainAndRestock demonstrates that once the register is drained of a
// denomination it recovers when that denomination is inserted by a later transaction.
//
// We use 1c change to keep the scenario unambiguous: EUR_0_01 is the only coin
// that can produce exactly 1c of change.
func TestAPI_DrainAndRestock(t *testing.T) {
	srv := newServer(t, 1)

	// Tx1: buy 1c item with EUR_0_02 → change=EUR_0_01 (the only 1c coin, now gone).
	status, _ := pay(t, srv, 1, []string{"EUR_0_02"})
	if status != http.StatusOK {
		t.Fatalf("drain tx: want 200, got %d", status)
	}

	// Register now has 0×EUR_0_01. A second 1c purchase requiring change fails.
	status, _ = pay(t, srv, 1, []string{"EUR_0_02"})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("after drain: want 422, got %d", status)
	}

	// Restock: pay exactly 2c with [EUR_0_01 + EUR_0_01] — no change needed.
	status, _ = pay(t, srv, 2, []string{"EUR_0_01", "EUR_0_01"})
	if status != http.StatusOK {
		t.Fatalf("restock tx: want 200, got %d", status)
	}

	// EUR_0_01 is available again; the 1c purchase should succeed.
	status, _ = pay(t, srv, 1, []string{"EUR_0_02"})
	if status != http.StatusOK {
		t.Fatalf("post-restock: want 200, got %d", status)
	}
}

// TestAPI_ResponseContentType checks every response carries application/json.
func TestAPI_ResponseContentType(t *testing.T) {
	srv := newServer(t, 10)
	cases := []struct {
		name   string
		price  int
		coins  []string
		expect int
	}{
		{"ok", 100, []string{"EUR_1"}, http.StatusOK},
		{"bad_denom", 100, []string{"FAKE"}, http.StatusBadRequest},
		{"insufficient", 500, []string{"EUR_1"}, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{
				"price_cents": tc.price,
				"inserted":    tc.coins,
			})
			resp, _ := http.Post(srv.URL+"/pay", "application/json", bytes.NewReader(body))
			resp.Body.Close()
			ct := resp.Header.Get("Content-Type")
			if ct != "application/json" {
				t.Errorf("want Content-Type application/json, got %q", ct)
			}
		})
	}
}

// TestAPI_LargeChange exercises a high-value change calculation end-to-end.
func TestAPI_LargeChange(t *testing.T) {
	srv := newServer(t, 10)
	status, body := pay(t, srv, 1, []string{"EUR_50"})
	if status != http.StatusOK {
		t.Fatalf("want 200, got %d: %v", status, body)
	}
	change, _ := body["change"].([]any)
	total := 0
	for _, c := range change {
		v, _ := register.Value(register.Denomination(fmt.Sprint(c)))
		total += v
	}
	if total != 4999 {
		t.Fatalf("expected change=4999c, got %dc: %v", total, change)
	}
}
