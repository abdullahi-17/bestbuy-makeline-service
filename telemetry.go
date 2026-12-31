package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

var deliveryLog = slog.New(slog.NewJSONHandler(os.Stdout, nil))
var traceFormat = regexp.MustCompile(`^00-([0-9a-f]{32})-([0-9a-f]{16})-(00|01)$`)
var deliveryCounts = map[string]*atomic.Uint64{
	"accepted": {}, "store_failed": {}, "ack_failed": {}, "quarantined": {}, "quarantine_failed": {},
}
var reconnects atomic.Uint64

func randomID(size int) string {
	b := make([]byte, size)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Messages from older producers have no trace context. Start a new trace for them.
func deliverySpan(parent any) *slog.Logger {
	value, _ := parent.(string)
	match := traceFormat.FindStringSubmatch(value)
	logger := deliveryLog.With("service", "makeline-service", "span_id", randomID(8))
	if match == nil || match[1] == strings.Repeat("0", 32) || match[2] == strings.Repeat("0", 16) {
		return logger.With("trace_id", randomID(16))
	}
	return logger.With("trace_id", match[1], "parent_span_id", match[2])
}

func metricsHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintln(w, "# TYPE retailops_deliveries_total counter")
	for outcome, count := range deliveryCounts {
		fmt.Fprintf(w, "retailops_deliveries_total{outcome=%q} %d\n", outcome, count.Load())
	}
	fmt.Fprintln(w, "# TYPE retailops_consumer_reconnects_total counter")
	fmt.Fprintf(w, "retailops_consumer_reconnects_total %d\n", reconnects.Load())
}

func startMetrics(ctx context.Context) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", metricsHandler)
	server := &http.Server{Addr: "127.0.0.1:9101", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			deliveryLog.Warn("Metrics listener unavailable", "error", err)
		}
	}()
	go func() { <-ctx.Done(); server.Close() }()
}
