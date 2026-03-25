package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jonioliveira/currywurst/internal/register"
)

type payRequest struct {
	PriceCents int                     `json:"price_cents"`
	Inserted   []register.Denomination `json:"inserted"`
}

type payResponse struct {
	Change []register.Denomination `json:"change"`
}

type errResponse struct {
	Error string `json:"error"`
}

// Handler returns an http.ServeMux wired with all routes.
func Handler(reg *register.Register, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /pay", payHandler(reg, logger))
	mux.HandleFunc("GET /health", healthHandler)
	return mux
}

func payHandler(reg *register.Register, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		status := http.StatusOK
		reason := ""
		priceCents := 0
		changeDue := 0

		defer func() {
			lvl := slog.LevelInfo
			if status >= 500 {
				lvl = slog.LevelError
			}
			logger.Log(r.Context(), lvl, "pay",
				"status", status,
				"reason", reason,
				"price_cents", priceCents,
				"change_due_cents", changeDue,
				"duration_us", time.Since(start).Microseconds(),
			)
		}()

		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var req payRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			status, reason = http.StatusBadRequest, "invalid_json"
			writeErr(w, status, "invalid JSON: "+err.Error())
			return
		}
		priceCents = req.PriceCents

		if req.PriceCents < 0 {
			status, reason = http.StatusBadRequest, "negative_price"
			writeErr(w, status, "price_cents must be non-negative")
			return
		}

		if len(req.Inserted) == 0 && req.PriceCents > 0 {
			status, reason = http.StatusBadRequest, "no_coins_inserted"
			writeErr(w, status, "inserted coins required when price_cents > 0")
			return
		}

		// Compute changeDue before Pay so it appears in logs even when Pay fails
		// (e.g. cannot_make_change: money was owed but register couldn't dispense it).
		changeDue = sumDenominations(req.Inserted) - req.PriceCents

		res, err := reg.Pay(req.PriceCents, req.Inserted)
		if err != nil {
			status, reason = classifyError(err)
			writeErr(w, status, err.Error())
			return
		}

		reason = "ok"
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(payResponse{Change: res.Change})
	}
}

// sumDenominations returns the total cent value of a denomination slice.
// Unknown denominations contribute 0; callers should validate before invoking.
func sumDenominations(denoms []register.Denomination) int {
	total := 0
	for _, d := range denoms {
		v, _ := register.Value(d)
		total += v
	}
	return total
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}

func classifyError(err error) (status int, reason string) {
	switch {
	case errors.Is(err, register.ErrInvalidPrice):
		return http.StatusBadRequest, "invalid_price"
	case errors.Is(err, register.ErrUnknownDenomination):
		return http.StatusBadRequest, "unknown_denomination"
	case errors.Is(err, register.ErrInsufficientPayment):
		return http.StatusUnprocessableEntity, "insufficient_payment"
	case errors.Is(err, register.ErrCannotMakeChange):
		return http.StatusUnprocessableEntity, "cannot_make_change"
	default:
		return http.StatusInternalServerError, "internal_error"
	}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(errResponse{Error: msg})
}

