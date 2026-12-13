//go:build integration

package main

import (
	"testing"
)

func TestCosmosDBConnection(t *testing.T) {
	service, err := initDatabase(AZURE_COSMOS_DB_SQL_API)

	if err != nil {
		t.Fatalf("Database initialization failed: %v", err)
	}

	orders, err := service.repo.GetPendingOrders()

	if err != nil {
		t.Fatalf("Failed to retrieve orders: %v", err)
	}

	t.Log("Successfully connected to Azure Cosmos DB")
	t.Logf("Pending orders found: %d", len(orders))
}
