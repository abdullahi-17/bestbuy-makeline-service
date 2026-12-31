package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/data/azcosmos"
)

type PartitionKey struct {
	Key   string
	Value string
}

type CosmosDBOrderRepo struct {
	db           *azcosmos.ContainerClient
	partitionKey PartitionKey
}

func NewCosmosDBOrderRepoWithManagedIdentity(cosmosDbEndpoint string, dbName string, containerName string, partitionKey PartitionKey) (*CosmosDBOrderRepo, error) {
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		log.Printf("failed to create cosmosdb workload identity credential: %v\n", err)
		return nil, err
	}

	opts := azcosmos.ClientOptions{
		EnableContentResponseOnWrite: true,
	}

	client, err := azcosmos.NewClient(cosmosDbEndpoint, cred, &opts)
	if err != nil {
		log.Printf("failed to create cosmosdb client: %v\n", err)
		return nil, err
	}

	// create a cosmos container
	container, err := client.NewContainer(dbName, containerName)
	if err != nil {
		log.Printf("failed to create cosmosdb container: %v\n", err)
		return nil, err
	}

	return &CosmosDBOrderRepo{container, partitionKey}, nil
}

func NewCosmosDBOrderRepo(cosmosDbEndpoint string, dbName string, containerName string, cosmosDbKey string, partitionKey PartitionKey) (*CosmosDBOrderRepo, error) {
	cred, err := azcosmos.NewKeyCredential(cosmosDbKey)
	if err != nil {
		log.Printf("failed to create cosmosdb key credential: %v\n", err)
		return nil, err
	}

	// create a cosmos client
	client, err := azcosmos.NewClientWithKey(cosmosDbEndpoint, cred, nil)
	if err != nil {
		log.Printf("failed to create cosmosdb client: %v\n", err)
		return nil, err
	}

	// create a cosmos container
	container, err := client.NewContainer(dbName, containerName)
	if err != nil {
		log.Printf("failed to create cosmosdb container: %v\n", err)
		return nil, err
	}

	return &CosmosDBOrderRepo{container, partitionKey}, nil
}

func (r *CosmosDBOrderRepo) GetPendingOrders() ([]Order, error) {
	var orders []Order

	pk := azcosmos.NewPartitionKeyString(r.partitionKey.Value)
	opt := &azcosmos.QueryOptions{
		QueryParameters: []azcosmos.QueryParameter{
			{Name: "@status", Value: Pending},
		},
	}
	queryPager := r.db.NewQueryItemsPager("SELECT * FROM o WHERE o.status = @status", pk, opt)

	for queryPager.More() {
		queryResponse, err := queryPager.NextPage(context.Background())
		if err != nil {
			log.Printf("failed to get next page: %v\n", err)
			return nil, err
		}

		for _, item := range queryResponse.Items {
			var order Order
			err := json.Unmarshal(item, &order)
			if err != nil {
				log.Printf("failed to deserialize order: %v\n", err)
				return nil, err
			}
			orders = append(orders, order)
		}
	}
	return orders, nil
}

func (r *CosmosDBOrderRepo) GetOrder(id string) (Order, error) {
	pk := azcosmos.NewPartitionKeyString(r.partitionKey.Value)
	opt := &azcosmos.QueryOptions{
		QueryParameters: []azcosmos.QueryParameter{
			{Name: "@orderId", Value: id},
		},
	}
	queryPager := r.db.NewQueryItemsPager("SELECT * FROM o WHERE o.orderId = @orderId", pk, opt)

	for queryPager.More() {
		queryResponse, err := queryPager.NextPage(context.Background())
		if err != nil {
			log.Printf("failed to get next page: %v\n", err)
			return Order{}, err
		}

		for _, item := range queryResponse.Items {
			var order Order
			err := json.Unmarshal(item, &order)
			if err != nil {
				log.Printf("failed to deserialize order: %v\n", err)
				return Order{}, err
			}
			return order, nil
		}
	}
	return Order{}, nil
}

func (r *CosmosDBOrderRepo) InsertOrder(o Order) error {
	pk := azcosmos.NewPartitionKeyString(r.partitionKey.Value)
	doc := map[string]any{"id": o.OrderID, "orderId": o.OrderID, "customerId": o.CustomerID, "items": o.Items, "status": Pending, r.partitionKey.Key: r.partitionKey.Value}
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = r.db.CreateItem(ctx, pk, body, nil)
	var response *azcore.ResponseError
	if errors.As(err, &response) && response.StatusCode == 409 {
		return checkReplay(r, o)
	}
	return err
}

func (r *CosmosDBOrderRepo) UpdateOrder(order Order) error {
	var existingOrderId string
	pk := azcosmos.NewPartitionKeyString(r.partitionKey.Value)
	opt := &azcosmos.QueryOptions{
		QueryParameters: []azcosmos.QueryParameter{
			{Name: "@orderId", Value: order.OrderID},
		},
	}
	queryPager := r.db.NewQueryItemsPager("SELECT * FROM o WHERE o.orderId = @orderId", pk, opt)

	for queryPager.More() {
		queryResponse, err := queryPager.NextPage(context.Background())
		if err != nil {
			return err
		}

		for _, item := range queryResponse.Items {
			var order map[string]interface{}
			err = json.Unmarshal(item, &order)
			if err != nil {
				log.Printf("failed to deserialize order: %v\n", err)
				return err
			}
			existingOrderId, _ = order["id"].(string)
			break
		}
	}

	if existingOrderId == "" {
		return errTransition
	}
	patch := azcosmos.PatchOperations{}
	patch.SetCondition("FROM c WHERE c.status = 0")

	if order.Status == Complete {
		patch.SetCondition("FROM c WHERE c.status IN (0, 1)")
		patch.AppendSet("/analyticsPending", true)
		patch.AppendSet("/fulfilledAt", time.Now().UTC().Format(time.RFC3339))
	}

	patch.AppendReplace("/status", order.Status)

	_, err := r.db.PatchItem(context.Background(), pk, existingOrderId, patch, nil)
	if err != nil {
		var response *azcore.ResponseError
		if errors.As(err, &response) && response.StatusCode == 412 {
			return errTransition
		}
		return err
	}

	return nil
}
