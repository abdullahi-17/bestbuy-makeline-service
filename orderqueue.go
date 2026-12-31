package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
	"github.com/Azure/go-amqp"
)

var validID = regexp.MustCompile(`^[0-9]{1,30}$`)
var errInvalid = errors.New("invalid or conflicting order")
var errTransition = errors.New("order missing or status already changed")

func decodeOrder(data []byte) (Order, error) {
	// Service Bus may encode the JSON body as a string.
	var inner string
	if json.Unmarshal(data, &inner) == nil {
		data = []byte(inner)
	}
	var o Order
	if json.Unmarshal(data, &o) != nil || !validID.MatchString(o.OrderID) || o.CustomerID == "" || o.Status != Pending || len(o.Items) == 0 || len(o.Items) > 100 {
		return Order{}, errInvalid
	}
	for _, line := range o.Items {
		if line.Product < 1 || line.Quantity < 1 || line.Quantity > 100 || line.Price <= 0 {
			return Order{}, errInvalid
		}
	}
	return o, nil
}

func processDelivery(data []byte, parent any, store func(Order) error, accept, quarantine func() error) error {
	started := time.Now()
	span := deliverySpan(parent)
	finish := func(outcome string, err error) error {
		deliveryCounts[outcome].Add(1)
		span.Info("Delivery finished", "event", "delivery", "outcome", outcome,
			"duration_ms", float64(time.Since(started).Microseconds())/1000)
		return err
	}
	o, err := decodeOrder(data)
	if err == nil {
		err = store(o)
	}
	if errors.Is(err, errInvalid) {
		if err := quarantine(); err != nil {
			return finish("quarantine_failed", err)
		}
		return finish("quarantined", nil)
	}
	// Leave failed writes unsettled so the broker can redeliver.
	if err != nil {
		return finish("store_failed", err)
	}
	if err := accept(); err != nil {
		return finish("ack_failed", err)
	}
	return finish("accepted", nil)
}

func consumeOrders(ctx context.Context, repo OrderRepo) {
	delay := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := receiveOrders(ctx, repo)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > time.Minute {
			delay = time.Second
		}
		reconnects.Add(1)
		deliveryLog.Warn("Queue consumer retry", "service", "makeline-service", "event", "reconnect", "error_type", fmt.Sprintf("%T", err), "delay_ms", delay.Milliseconds())
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func receiveOrders(ctx context.Context, repo OrderRepo) error {
	name := os.Getenv("ORDER_QUEUE_NAME")
	if name == "" {
		return errors.New("ORDER_QUEUE_NAME is not set")
	}
	if os.Getenv("USE_WORKLOAD_IDENTITY_AUTH") == "true" {
		host := os.Getenv("AZURE_SERVICEBUS_FULLYQUALIFIEDNAMESPACE")
		if host == "" {
			host = os.Getenv("ORDER_QUEUE_HOSTNAME")
		}
		if host == "" {
			return errors.New("missing Service Bus host")
		}
		cred, err := azidentity.NewDefaultAzureCredential(nil)
		if err != nil {
			return err
		}
		client, err := azservicebus.NewClient(host, cred, nil)
		if err != nil {
			return err
		}
		defer client.Close(context.Background())
		receiver, err := client.NewReceiverForQueue(name, nil)
		if err != nil {
			return err
		}
		defer receiver.Close(context.Background())
		for {
			messages, err := receiver.ReceiveMessages(ctx, 1, nil)
			if err != nil {
				return err
			}
			for _, m := range messages {
				err = processDelivery(m.Body, m.ApplicationProperties["traceparent"], repo.InsertOrder,
					func() error { return receiver.CompleteMessage(ctx, m, nil) },
					func() error { return receiver.DeadLetterMessage(ctx, m, nil) })
				if err != nil {
					return err
				}
			}
		}
	}
	for _, key := range []string{"ORDER_QUEUE_URI", "ORDER_QUEUE_USERNAME", "ORDER_QUEUE_PASSWORD"} {
		if os.Getenv(key) == "" {
			return fmt.Errorf("%s is not set", key)
		}
	}
	conn, err := amqp.Dial(ctx, os.Getenv("ORDER_QUEUE_URI"), &amqp.ConnOptions{
		SASLType: amqp.SASLTypePlain(os.Getenv("ORDER_QUEUE_USERNAME"), os.Getenv("ORDER_QUEUE_PASSWORD")),
	})
	if err != nil {
		return err
	}
	defer conn.Close()
	session, err := conn.NewSession(ctx, nil)
	if err != nil {
		return err
	}
	receiver, err := session.NewReceiver(ctx, name, &amqp.ReceiverOptions{Credit: 1})
	if err != nil {
		return err
	}
	for {
		m, err := receiver.Receive(ctx, nil)
		if err != nil {
			return err
		}
		accept := func() error { return receiver.AcceptMessage(ctx, m) }
		err = processDelivery(m.GetData(), m.ApplicationProperties["traceparent"], repo.InsertOrder, accept, func() error {
			// Confirm the quarantine copy before removing the original delivery.
			timeout, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			sender, err := session.NewSender(timeout, name+".dead", nil)
			if err != nil {
				return err
			}
			defer sender.Close(timeout)
			copy := amqp.NewMessage(m.GetData())
			copy.Header = &amqp.MessageHeader{Durable: true}
			if err = sender.Send(timeout, copy, nil); err != nil {
				return err
			}
			return accept()
		})
		if err != nil {
			return err
		}
	}
}
