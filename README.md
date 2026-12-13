# RetailOps | Makeline Service

Store Admin uses this Go API to collect orders and confirm fulfillment. When an employee refreshes the queue, Makeline reads messages from Azure Service Bus, saves them in Cosmos DB and returns pending orders. An order can still appear in Store Admin after its message leaves the queue.

| Request | What it does |
|---|---|
| GET /health | Returns the service status and application version. |
| GET /order/fetch | Collects queued orders and retrieves pending orders from storage. |
| GET /order/:id | Reads a saved order by ID. |
| PUT /order | Updates the order. Status 0 means pending, 1 means processing and 2 means complete. |

## Fulfilled sales on Azure

The AKS deployment uses Workload Identity. Makeline has the `Azure Service Bus Data Receiver` role on the orders queue, access to the Cosmos DB orders container and permission to send events to Event Hubs. The order database is orderdb and the partition key is /storeId.

On fulfillment, Makeline records the time and sets analyticsPending. With the Cosmos DB backend and both EVENTHUB_NAMESPACE and EVENTHUB_NAME configured, the worker checks for flagged orders every 15 seconds. It sends one event per valid line item and clears the flag after publishing. Retries reuse the original fulfillment time and event ID.

Run `go test -mod=readonly -v ./...` to check the sales calculation and pending-order exclusion. The example totals $2,699.97 CAD. To verify delivery through Stream Analytics, compare a real test order with its [sales records](https://github.com/abdullahi-17/CST8915-FInal-Project/blob/main/docs/analytics.md).

## Running the app locally

Use [Go](https://golang.org/doc/install) 1.25 or later with [Docker](https://docs.docker.com/get-docker/) and [Docker Compose](https://docs.docker.com/compose/install/). Start only the local broker and database to avoid running the Lab 8 virtual customer. If RabbitMQ is already running for Order Service, start only mongodb.

```bash
docker compose up -d rabbitmq mongodb
export ORDER_QUEUE_URI=amqp://localhost
export ORDER_QUEUE_USERNAME=username
export ORDER_QUEUE_PASSWORD=password
export ORDER_QUEUE_NAME=orders
export ORDER_DB_URI=mongodb://localhost:27017
export ORDER_DB_NAME=orderdb
export ORDER_DB_COLLECTION_NAME=orders
go run .
```

Use a fresh shell without Azure settings for this local setup. Send a test order through Order Service, then use [test-makeline-service.http](./test-makeline-service.http) with [REST Client](https://marketplace.visualstudio.com/items?itemName=humao.rest-client) on port 3001. Use the ID and items returned by the fetch request for any update. Check the saved status with [MongoSH](https://docs.mongodb.com/mongodb-shell/install/) in the orders collection of orderdb.

The local MongoDB path exercises order processing. The sales worker runs with Cosmos DB for NoSQL.

The [original setup notes](https://github.com/abdullahi-17/bestbuy-makeline-service/blob/7bcabffee125d28a0c483a4233413b92057d2a7c/README.md) cover the starter project’s alternative broker and database settings. Use the project Terraform configuration for the AKS deployment.

## Deployment and project credits

A push to main runs the [deployment workflow](.github/workflows/deploy.yaml). It publishes a Docker image tagged with the commit hash, updates makeline-service in the retailops namespace and waits for AKS to finish the rollout. [View the recorded deployment](https://github.com/abdullahi-17/bestbuy-makeline-service/actions/runs/49059084837).

I adapted the Lab 8 Algonquin Pet Store code for the CST8915 Best Buy project. The [project report](https://github.com/abdullahi-17/CST8915-FInal-Project#starter-code-and-ai-use) links the starter versions and describes how I used ChatGPT and Codex for development, testing and documentation.
