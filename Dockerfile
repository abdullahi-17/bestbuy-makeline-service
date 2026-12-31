FROM golang:1.27-alpine AS builder

WORKDIR /app

COPY . /app

RUN go build -o main .

FROM alpine:latest AS runner

RUN apk upgrade --no-cache

ARG APP_VERSION=0.1.0

COPY --from=builder /app/main .

EXPOSE 3001

ENV APP_VERSION=$APP_VERSION

USER 10001:10001

CMD ["./main"]
