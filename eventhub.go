package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azeventhubs"
)

func publishSalesEvents(events []SalesEvent) error {
	if len(events) == 0 {
		return nil
	}

	namespace := os.Getenv("EVENTHUB_NAMESPACE")
	hubName := os.Getenv("EVENTHUB_NAME")

	if namespace == "" || hubName == "" {
		return fmt.Errorf("Event Hub configuration is missing")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 15*time.Second,
	)
	defer cancel()

	credential, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return fmt.Errorf("Azure authentication failed: %w", err)
	}

	producer, err := azeventhubs.NewProducerClient(
		namespace, hubName, credential, nil,
	)
	if err != nil {
		return fmt.Errorf("Event Hub client creation failed: %w", err)
	}
	defer producer.Close(ctx)

	batch, err := producer.NewEventDataBatch(ctx, nil)
	if err != nil {
		return fmt.Errorf("batch creation failed: %w", err)
	}

	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			return fmt.Errorf("event serialization failed: %w", err)
		}

		err = batch.AddEventData(
			&azeventhubs.EventData{Body: data}, nil,
		)
		if err != nil {
			return fmt.Errorf("adding event to batch failed: %w", err)
		}
	}

	err = producer.SendEventDataBatch(ctx, batch, nil)
	if err != nil {
		return fmt.Errorf("publishing sales events failed: %w", err)
	}

	log.Printf("Published %d sales events to Event Hubs", len(events))

	return nil
}
