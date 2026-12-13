package main

import "testing"

func TestMissingQueueSettings(t *testing.T) {
	t.Setenv("USE_WORKLOAD_IDENTITY_AUTH", "false")
	t.Setenv("ORDER_QUEUE_NAME", "")
	if _, err := getOrdersFromQueue(); err == nil || err.Error() != "ORDER_QUEUE_NAME is not set" {
		t.Fatalf("Expected a missing queue name, got %v", err)
	}

	t.Setenv("ORDER_QUEUE_NAME", "orders")
	t.Setenv("ORDER_QUEUE_URI", "amqp://localhost")
	t.Setenv("ORDER_QUEUE_USERNAME", "")
	t.Setenv("ORDER_QUEUE_PASSWORD", "")
	if _, err := getOrdersFromQueue(); err == nil || err.Error() != "ORDER_QUEUE_USERNAME is not set" {
		t.Fatalf("Expected a missing username, got %v", err)
	}
}
