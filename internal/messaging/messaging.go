package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	DefaultExchange  = "cartlabs.events"
	DefaultQueue     = "cartlabs.notifications.v2"
	DeadExchange     = "cartlabs.dead"
	DeadQueue        = "cartlabs.notifications.dead"
	RetryExchange    = "cartlabs.retry"
	RetryQueue       = "cartlabs.notifications.retry"
	SearchQueue      = "cartlabs.search.v1"
	SearchDeadQueue  = "cartlabs.search.dead"
	SearchRetryQueue = "cartlabs.search.retry"
	maxAttempts      = 5
	maxDeliveries    = 3

	notificationsDeadKey = "notifications.failed"
	tracerName           = "github.com/christolx/cartlabs/messaging"
)

type Event struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurredAt"`
	Data       json.RawMessage `json:"data"`
}

type Publisher interface {
	Publish(context.Context, string, []byte) error
}

// awaitConfirm waits for the broker to ack the last publish on a channel in
// confirm mode.
func awaitConfirm(ctx context.Context, confirmations <-chan amqp.Confirmation, what string) error {
	select {
	case confirmation, ok := <-confirmations:
		if !ok || !confirmation.Ack {
			return fmt.Errorf("broker did not confirm %s", what)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
