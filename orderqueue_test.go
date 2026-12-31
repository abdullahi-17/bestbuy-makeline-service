package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestMissingQueueSettings(t *testing.T) {
	t.Setenv("USE_WORKLOAD_IDENTITY_AUTH", "false")
	t.Setenv("ORDER_QUEUE_NAME", "")
	if err := receiveOrders(t.Context(), nil); err == nil || err.Error() != "ORDER_QUEUE_NAME is not set" {
		t.Fatalf("Expected a missing queue name, got %v", err)
	}

	t.Setenv("ORDER_QUEUE_NAME", "orders")
	t.Setenv("ORDER_QUEUE_URI", "amqp://localhost")
	t.Setenv("ORDER_QUEUE_USERNAME", "")
	t.Setenv("ORDER_QUEUE_PASSWORD", "")
	if err := receiveOrders(t.Context(), nil); err == nil || err.Error() != "ORDER_QUEUE_USERNAME is not set" {
		t.Fatalf("Expected a missing username, got %v", err)
	}
}

type fakeRepo struct {
	OrderRepo
	saved  Order
	writes int
}

func (r *fakeRepo) GetOrder(id string) (Order, error) { return r.saved, nil }

func (r *fakeRepo) store(order Order) error {
	if r.saved.OrderID != "" {
		return checkReplay(r, order)
	}
	r.saved = order
	r.writes++
	return nil
}

func TestDeliveryRecovery(t *testing.T) {
	body := []byte(`{"orderId":"012345678901234567890123456789","customerId":"test","items":[{"productId":4,"quantity":2,"price":649.99}]}`)
	replay := body
	// The platform drill supplies both deliveries from the interrupted AMQP exchange.
	if path := os.Getenv("RETAILOPS_REPLAY_FIXTURE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var copies []string
		if err := json.Unmarshal(data, &copies); err != nil || len(copies) != 2 {
			t.Fatal("expected two AMQP deliveries")
		}
		body, replay = []byte(copies[0]), []byte(copies[1])
	}
	repo := &fakeRepo{}
	accepted, dead := 0, 0
	accept := func() error { accepted++; return nil }
	quarantine := func() error { dead++; return nil }
	fail := func(Order) error { return errTransition }
	if processDelivery(body, nil, fail, accept, quarantine) == nil || accepted != 0 || dead != 0 {
		t.Fatal("failed write settled a message")
	}
	if processDelivery(body, nil, repo.store, func() error { return errTransition }, quarantine) == nil || repo.writes != 1 {
		t.Fatal("lost acknowledgement should be retried")
	}
	repo.saved.Status = Complete
	if err := processDelivery(replay, nil, repo.store, accept, quarantine); err != nil {
		t.Fatal(err)
	}
	if accepted != 1 || repo.writes != 1 || repo.saved.Status != Complete {
		t.Fatal("replay changed a completed order")
	}
	t.Logf("replay writes=%d accepted=%d status=%d", repo.writes, accepted, repo.saved.Status)
	repo.saved.CustomerID = "other"
	for _, invalid := range [][]byte{body, []byte("bad json"), []byte("{}")} {
		if err := processDelivery(invalid, nil, repo.store, accept, quarantine); err != nil {
			t.Fatal(err)
		}
	}
	if accepted != 1 || dead != 3 {
		t.Fatal("invalid messages must be quarantined")
	}
}

func TestServiceBusString(t *testing.T) {
	order, err := decodeOrder([]byte(`"{\"orderId\":\"39425\",\"customerId\":\"test\",\"items\":[{\"productId\":4,\"quantity\":2,\"price\":649.99}]}"`))
	if err != nil || order.OrderID != "39425" {
		t.Fatal("expected a decoded order")
	}
}
