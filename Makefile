.PHONY: check run
check:
	go test -mod=readonly ./...
	go build -mod=readonly -o /dev/null .

run:
	go run .

.PHONY: compose-check
compose-check:
	docker compose config --quiet
