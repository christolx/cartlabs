package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/christolx/cartlabs/internal/domain"
)

type DeadLetterReplayer struct {
	channel       *amqp.Channel
	confirmations <-chan amqp.Confirmation
	exchange      string
}

func NewDeadLetterReplayer(connection *amqp.Connection, exchange string) (*DeadLetterReplayer, error) {
	channel, err := connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open dead-letter replay channel: %w", err)
	}
	if err := channel.Confirm(false); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("enable dead-letter replay confirms: %w", err)
	}
	if err := channel.ExchangeDeclare(exchange, "topic", true, false, false, false, nil); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("declare replay exchange: %w", err)
	}
	if err := channel.ExchangeDeclare(DeadExchange, "direct", true, false, false, false, nil); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("declare replay dead-letter exchange: %w", err)
	}
	if _, err := channel.QueueDeclare(DeadQueue, true, false, false, false, nil); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("declare replay dead-letter queue: %w", err)
	}
	if err := channel.QueueBind(DeadQueue, notificationsDeadKey, DeadExchange, false, nil); err != nil {
		_ = channel.Close()
		return nil, fmt.Errorf("bind replay dead-letter queue: %w", err)
	}
	return &DeadLetterReplayer{channel: channel, confirmations: channel.NotifyPublish(make(chan amqp.Confirmation, 1)), exchange: exchange}, nil
}

func (r *DeadLetterReplayer) Replay(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 1000 {
		return 0, domain.ErrInvalid
	}
	replayed := 0
	for replayed < limit {
		delivery, ok, err := r.channel.Get(DeadQueue, false)
		if err != nil {
			return replayed, fmt.Errorf("get dead-letter notification: %w", err)
		}
		if !ok {
			break
		}
		var event Event
		if err := json.Unmarshal(delivery.Body, &event); err != nil || event.Type == "" {
			if rejectErr := delivery.Reject(false); rejectErr != nil {
				return replayed, fmt.Errorf("reject invalid dead letter: %w", rejectErr)
			}
			continue
		}
		headers := delivery.Headers
		delete(headers, "x-retry-count")
		if err := r.channel.PublishWithContext(ctx, r.exchange, event.Type, false, false, amqp.Publishing{
			ContentType: "application/json", DeliveryMode: amqp.Persistent, Timestamp: time.Now().UTC(), Headers: injectTrace(ctx, headers), Body: delivery.Body,
		}); err != nil {
			_ = delivery.Nack(false, true)
			return replayed, fmt.Errorf("republish dead-letter notification: %w", err)
		}
		if err := awaitConfirm(ctx, r.confirmations, "dead-letter replay"); err != nil {
			_ = delivery.Nack(false, true)
			return replayed, err
		}
		if err := delivery.Ack(false); err != nil {
			return replayed, fmt.Errorf("ack replayed dead letter: %w", err)
		}
		replayed++
	}
	return replayed, nil
}

func (r *DeadLetterReplayer) Close() error { return r.channel.Close() }
