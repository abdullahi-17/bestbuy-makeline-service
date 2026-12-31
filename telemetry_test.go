package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDeliveryTrace(t *testing.T) {
	var fixture struct {
		Envelope struct {
			Body        json.RawMessage
			Traceparent string
		}
		Span struct {
			Trace string `json:"trace_id"`
			Span  string `json:"span_id"`
		}
	}
	fixture.Envelope.Body = json.RawMessage(`{"customerId":"fixture-customer","orderId":"42","items":[{"productId":4,"price":649.99,"quantity":1}]}`)
	fixture.Span.Trace = strings.Repeat("a", 32)
	fixture.Span.Span = strings.Repeat("b", 16)
	fixture.Envelope.Traceparent = "00-" + fixture.Span.Trace + "-" + fixture.Span.Span + "-01"
	if path := os.Getenv("RETAILOPS_TRACE_FIXTURE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &fixture); err != nil {
			t.Fatal(err)
		}
	}
	old := deliveryLog
	defer func() { deliveryLog = old }()
	var logs bytes.Buffer
	deliveryLog = slog.New(slog.NewJSONHandler(&logs, nil))
	before := deliveryCounts["accepted"].Load()
	repo := &fakeRepo{}
	if err := processDelivery(fixture.Envelope.Body, fixture.Envelope.Traceparent, repo.store, func() error { return nil }, func() error { return errors.New("unexpected quarantine") }); err != nil {
		t.Fatal(err)
	}
	var child map[string]any
	if err := json.Unmarshal(logs.Bytes(), &child); err != nil {
		t.Fatal(err)
	}
	if child["trace_id"] != fixture.Span.Trace || child["parent_span_id"] != fixture.Span.Span || child["span_id"] == fixture.Span.Span || child["outcome"] != "accepted" || repo.writes != 1 {
		t.Fatal("delivery span does not match checkout")
	}
	rec := httptest.NewRecorder()
	metricsHandler(rec, nil)
	if deliveryCounts["accepted"].Load() != before+1 || !strings.Contains(rec.Body.String(), `retailops_deliveries_total{outcome="accepted"}`) || strings.Contains(rec.Body.String(), fixture.Span.Trace) || strings.Contains(logs.String()+rec.Body.String(), "fixture-customer") {
		t.Fatal("incorrect metrics or private data")
	}
	t.Logf("trace=%s checkout=%s delivery=%s outcome=accepted", fixture.Span.Trace, fixture.Span.Span, child["span_id"])
}

func TestInvalidTraceIgnored(t *testing.T) {
	old := deliveryLog
	defer func() { deliveryLog = old }()
	for _, parent := range []any{nil, 17, "untrusted", "00-" + strings.Repeat("0", 32) + "-abcdefabcdefabcd-01"} {
		var logs bytes.Buffer
		deliveryLog = slog.New(slog.NewJSONHandler(&logs, nil))
		deliverySpan(parent).Info("test")
		if strings.Contains(logs.String(), "parent_span_id") || strings.Contains(logs.String(), "untrusted") {
			t.Fatal("invalid trace was trusted")
		}
	}
}

func TestFailedDeliveryMetrics(t *testing.T) {
	body := []byte(`{"customerId":"test","orderId":"42","items":[{"productId":4,"price":2,"quantity":1}]}`)
	failure := errors.New("test failure")
	for _, outcome := range []string{"ack_failed", "store_failed", "quarantined", "quarantine_failed"} {
		t.Run(outcome, func(t *testing.T) {
			before := deliveryCounts[outcome].Load()
			accepted := deliveryCounts["accepted"].Load()
			store := func(Order) error {
				switch outcome {
				case "store_failed":
					return failure
				case "ack_failed":
					return nil
				default:
					return errInvalid
				}
			}
			err := processDelivery(body, nil, store, func() error { return failure }, func() error {
				if outcome == "quarantined" {
					return nil
				}
				return failure
			})
			if (err == nil) != (outcome == "quarantined") || deliveryCounts[outcome].Load() != before+1 || deliveryCounts["accepted"].Load() != accepted {
				t.Fatal("incorrect delivery result or counters")
			}
		})
	}
}
