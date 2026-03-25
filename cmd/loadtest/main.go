// loadtest hammers a running currywurst server and reports throughput and
// latency percentiles. It is intentionally dependency-free.
//
// Usage:
//
//	go run ./cmd/loadtest [flags]
//
// Flags:
//
//	-url          Target URL (default http://localhost:8080/pay)
//	-concurrency  Number of parallel workers (default 10)
//	-duration     Test duration, e.g. 30s (default 10s)
//	-price        price_cents per request (default 50)
//	-coin         Denomination to insert (default EUR_1)
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

func main() {
	url := flag.String("url", "http://localhost:8080/pay", "target URL")
	concurrency := flag.Int("concurrency", 10, "parallel workers")
	duration := flag.Duration("duration", 10*time.Second, "test duration")
	price := flag.Int("price", 50, "price_cents per request")
	coin := flag.String("coin", "EUR_1", "denomination to insert")
	flag.Parse()

	body, err := json.Marshal(map[string]any{
		"price_cents": *price,
		"inserted":    []string{*coin},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal: %v\n", err)
		os.Exit(1)
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: *concurrency,
		},
	}

	deadline := time.Now().Add(*duration)

	fmt.Printf("Running load test: url=%s concurrency=%d duration=%s price=%dc coin=%s\n\n",
		*url, *concurrency, *duration, *price, *coin)

	// Collect results under a mutex rather than a bounded channel — the channel
	// approach deadlocks when workers produce faster than the buffer allows and
	// main is blocked in wg.Wait().
	var (
		mu           sync.Mutex
		latencies    []time.Duration
		statusCounts = map[int]int{}
		reasonCounts = map[string]int{}
	)

	var wg sync.WaitGroup
	for range *concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				start := time.Now()
				status, reason := doRequest(client, *url, body)
				lat := time.Since(start)
				mu.Lock()
				latencies = append(latencies, lat)
				statusCounts[status]++
				if reason != "" {
					reasonCounts[reason]++
				}
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	n := len(latencies)
	if n == 0 {
		fmt.Println("no requests completed")
		return
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })

	rps := float64(n) / duration.Seconds()
	success := statusCounts[http.StatusOK]
	successPct := 100 * float64(success) / float64(n)

	fmt.Printf("Results\n")
	fmt.Printf("  Total requests : %d\n", n)
	fmt.Printf("  RPS            : %.0f\n", rps)
	fmt.Printf("  Success (200)  : %d (%.1f%%)\n", success, successPct)
	fmt.Println()
	fmt.Printf("Status codes\n")
	codes := make([]int, 0, len(statusCounts))
	for code := range statusCounts {
		codes = append(codes, code)
	}
	sort.Ints(codes)
	for _, code := range codes {
		fmt.Printf("  %d : %d\n", code, statusCounts[code])
	}
	if len(reasonCounts) > 0 {
		fmt.Println()
		fmt.Printf("Error reasons\n")
		reasons := make([]string, 0, len(reasonCounts))
		for reason := range reasonCounts {
			reasons = append(reasons, reason)
		}
		sort.Strings(reasons)
		for _, reason := range reasons {
			fmt.Printf("  %-30s : %d\n", reason, reasonCounts[reason])
		}
	}
	fmt.Println()
	fmt.Printf("Latency\n")
	fmt.Printf("  Mean : %s\n", mean(latencies))
	fmt.Printf("  P50  : %s\n", percentile(latencies, 50))
	fmt.Printf("  P95  : %s\n", percentile(latencies, 95))
	fmt.Printf("  P99  : %s\n", percentile(latencies, 99))
	fmt.Printf("  Max  : %s\n", latencies[n-1])
}

func doRequest(client *http.Client, url string, body []byte) (status int, reason string) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, "build_request_error"
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return 0, "network_error"
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var errBody struct {
			Error string `json:"error"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&errBody); err != nil {
			return resp.StatusCode, "decode_error"
		}
		return resp.StatusCode, errBody.Error
	}

	io.ReadAll(resp.Body)
	return resp.StatusCode, ""
}

func mean(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	var sum time.Duration
	for _, v := range d {
		sum += v
	}
	return sum / time.Duration(len(d))
}

func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * float64(p) / 100)
	return sorted[idx]
}
