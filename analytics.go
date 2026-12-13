package main

import (
	"fmt"
	"math"
)

type SalesEvent struct {
	EventID        string `json:"eventId"`
	OrderID        string `json:"orderId"`
	ProductID      int    `json:"productId"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unitPriceCents"`
	Status         string `json:"status"`
	FulfilledAt    string `json:"fulfilledAt"`
}

func buildSalesEvents(order Order, fulfilledAt string) []SalesEvent {
	events := make([]SalesEvent, 0)

	if order.Status != Complete {
		return events
	}

	for index, item := range order.Items {
		if item.Quantity <= 0 || item.Price < 0 {
			continue
		}

		event := SalesEvent{
			EventID: fmt.Sprintf("%s-%d-%d",
				order.OrderID, item.Product, index),
			OrderID:        order.OrderID,
			ProductID:      item.Product,
			Quantity:       item.Quantity,
			UnitPriceCents: int64(math.Round(item.Price * 100)),
			Status:         "Fulfilled",
			FulfilledAt:    fulfilledAt,
		}

		events = append(events, event)
	}

	return events
}
