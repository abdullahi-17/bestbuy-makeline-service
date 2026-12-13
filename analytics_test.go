package main

import "testing"

func TestSalesEventCalculation(t *testing.T) {
	order := Order{
		OrderID: "1001",
		Status:  Complete,
		Items: []Item{
			{Product: 4, Quantity: 2, Price: 649.99},
			{Product: 1, Quantity: 1, Price: 1399.99},
		},
	}

	const fulfilledAt = "2026-12-12T19:00:00Z"
	events := buildSalesEvents(order, fulfilledAt)

	if len(events) != 2 {
		t.Fatalf("Expected 2 events, got %d", len(events))
	}

	var revenue int64

	for _, event := range events {
		if event.FulfilledAt != fulfilledAt {
			t.Fatalf("Expected saved fulfillment time %s, got %s", fulfilledAt, event.FulfilledAt)
		}
		revenue += int64(event.Quantity) * event.UnitPriceCents
	}

	if revenue != 269997 {
		t.Fatalf("Expected 269997 cents, got %d", revenue)
	}

	t.Logf("Verified revenue: $%.2f CAD", float64(revenue)/100)
}

func TestPendingOrdersExcluded(t *testing.T) {
	order := Order{
		OrderID: "1002",
		Status:  Pending,
		Items: []Item{
			{Product: 4, Quantity: 1, Price: 649.99},
		},
	}

	if len(buildSalesEvents(order, "")) != 0 {
		t.Fatal("Pending orders should not generate sales")
	}

	t.Log("Pending orders successfully excluded")
}
