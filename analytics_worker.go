package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"
)

type AnalyticsOrder struct {
	Order
	ID          string `json:"id"`
	FulfilledAt string `json:"fulfilledAt"`
}

func (r *CosmosDBOrderRepo) processSalesEvents() {
	pk := azcosmos.NewPartitionKeyString(r.partitionKey.Value)

	query := "SELECT * FROM c WHERE c.analyticsPending = true AND c.status = 2"

	pager := r.db.NewQueryItemsPager(query, pk, nil)

	for pager.More() {
		response, err := pager.NextPage(context.Background())
		if err != nil {
			log.Printf("Analytics query failed: %v", err)
			return
		}

		for _, document := range response.Items {
			var order AnalyticsOrder

			if err := json.Unmarshal(document, &order); err != nil {
				log.Printf("Analytics decoding failed: %v", err)
				continue
			}

			events := buildSalesEvents(order.Order)

			if len(events) == 0 {
				log.Printf("No valid sales items for order %s", order.OrderID)
				continue
			}

			for i := range events {
				events[i].FulfilledAt = order.FulfilledAt
			}

			if err := publishSalesEvents(events); err != nil {
				log.Printf("Analytics publishing failed: %v", err)
				continue
			}

			patch := azcosmos.PatchOperations{}
			patch.AppendSet("/analyticsPending", false)

			_, err = r.db.PatchItem(
				context.Background(), pk, order.ID, patch, nil,
			)

			if err != nil {
				log.Printf("Analytics confirmation failed: %v", err)
				continue
			}

			log.Printf("Analytics published for order %s", order.OrderID)
		}
	}
}

func (r *CosmosDBOrderRepo) startAnalyticsWorker() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		r.processSalesEvents()
		<-ticker.C
	}
}
