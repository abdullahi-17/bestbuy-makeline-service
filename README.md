# RetailOps | Fulfillment service (Makeline)

[Azure Kubernetes Platform](https://github.com/abdullahi-17/CST8915-FInal-Project) · [Deployment evidence](https://github.com/abdullahi-17/bestbuy-makeline-service/actions/runs/49065066600)

The Go worker consumes queued orders independently of Store Admin. It stores each order before settling delivery. A matching replay keeps the existing order status. Conflicting payloads and malformed messages go to the Service Bus dead-letter queue or a separate RabbitMQ queue named after the source with a .dead suffix. Ensure the local broker permits that destination. Failed writes leave deliveries unsettled and the consumer reconnects with backoff up to 30 seconds.

Upgrade the checkout producer and consumer together. Older queued payloads without orderId need migration or manual review before replay. Existing numeric order IDs remain readable. Only pending orders can enter processing. A pending or processing order can complete once.

| Request | What it does |
|---|---|
| GET /health | Returns the service status and application version. |
| GET /order/fetch | Reads pending orders from storage without polling the broker. |
| GET /order/:id | Reads a saved order by ID. |
| PUT /order | Updates the order. Status 0 means pending, 1 means processing and 2 means complete. |

## Fulfilled sales on Azure

The AKS deployment uses Workload Identity. Makeline has the `Azure Service Bus Data Receiver` role on the orders queue, access to the Cosmos DB orders container and permission to send events to Event Hubs. The order database is orderdb and the partition key is /storeId.

On fulfillment, Makeline records the time and sets analyticsPending. With the Cosmos DB backend and both EVENTHUB_NAMESPACE and EVENTHUB_NAME configured, the worker checks for flagged orders every 15 seconds. It sends one event per valid line item and clears the flag after publishing. Retries reuse the original fulfillment time and event ID.

Run `go test -mod=readonly -v ./...` to check the sales calculation and pending-order exclusion. The example totals $2,699.97 CAD. To verify delivery through Stream Analytics, compare a real test order with its [sales records](https://github.com/abdullahi-17/CST8915-FInal-Project/blob/main/docs/analytics.md).

## Run locally

Use [Go](https://golang.org/doc/install) 1.26 or later with [Docker](https://docs.docker.com/get-docker/) and [Docker Compose](https://docs.docker.com/compose/install/). Start only the local broker and database to avoid running the Lab 8 virtual customer. If RabbitMQ is already running for Order Service, start only mongodb.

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

## Developer checks

Use [the example](.env.example) as a reference for local shell variables. The Makefile does not load it automatically. Run `make check` to verify this service and `make run` to start it with the settings above. Run `make compose-check` to validate the Compose configuration without starting containers.

## Deployment and project credits

[Service CI](.github/workflows/ci.yaml) runs on pull requests targeting main, pushes to main and manual verification. It scans the source, dependency locks and Dockerfile, runs the local checks, then builds and scans a Docker image on the runner. The image stays on the runner.

[Publish and deploy](.github/workflows/deploy.yaml) is manual. It requires main, explicit confirmation, the repository variable `ENABLE_AKS_DEPLOY=true` and a successful verification job. The rebuilt release image must pass a second scan before Docker Hub login. Leave the variable unset for the retired Azure environment. The recorded deployment above predates this change.

I adapted the Algonquin Pet Store starter code for CST8915. See [starter versions and AI assistance](https://github.com/abdullahi-17/CST8915-FInal-Project#starter-code-and-ai-use) for the original sources and my contributions.

## Delivery telemetry

Read `http://127.0.0.1:9101/metrics` from the service host. The counters track delivery attempts, failed writes, failed acknowledgements, quarantine outcomes and consumer reconnects. A replay can be accepted twice while the database still contains one order. Use sales records for business reports.

The delivery log links the consumer span to the producer through the broker's `traceparent` application property. Missing or malformed properties start an independent trace. Order processing continues even if the metrics port is occupied.

The RabbitMQ Compose service enables the Prometheus plugin on loopback port 15692. The platform monitoring profile reads the orders queue through `/metrics/per-object`. Restarting an existing broker can interrupt orders, so use a disposable development instance for this check.
