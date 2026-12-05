package messaging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/christolx/cartlabs/internal/domain"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type Consumer struct {
	channel       *amqp.Channel
	messages      <-chan amqp.Delivery
	confirmations <-chan amqp.Confirmation
	retryExchange string
	retryKey      string
	name          string
}

type ConsumerConfig struct {
	Exchange      string
	Queue         string
	Consumer      string
	Bindings      []string
	RetryExchange string
	RetryQueue    string
	RetryKey      string
	DeadExchange  string
	DeadQueue     string
	DeadKey       string
}

func NewNotificationConsumer(connection *amqp.Connection, exchange, queue string) (*Consumer, error) {
	return NewConsumer(connection, ConsumerConfig{Exchange: exchange, Queue: queue, Consumer: "cartlabs-worker-notifications",
		Bindings: []string{"purchase.#", "order.#", "notifications.retry"}, RetryExchange: RetryExchange,
		RetryQueue: RetryQueue, RetryKey: "notifications.retry", DeadExchange: DeadExchange, DeadQueue: DeadQueue, DeadKey: notificationsDeadKey})
}

func NewSearchConsumer(connection *amqp.Connection, exchange string) (*Consumer, error) {
	return NewConsumer(connection, ConsumerConfig{Exchange: exchange, Queue: SearchQueue, Consumer: "cartlabs-worker-search",
		Bindings: []string{"catalog.search.#", "search.retry"}, RetryExchange: RetryExchange,
		RetryQueue: SearchRetryQueue, RetryKey: "search.retry", DeadExchange: DeadExchange, DeadQueue: SearchDeadQueue, DeadKey: "search.failed"})
}

func NewConsumer(connection *amqp.Connection, cfg ConsumerConfig) (*Consumer, error) {
	channel, err := connection.Channel()
	if err != nil {
		return nil, fmt.Errorf("open consumer channel: %w", err)
	}
	closeWith := func(err error) (*Consumer, error) {
		_ = channel.Close()
		return nil, err
	}
	if err := channel.ExchangeDeclare(cfg.Exchange, "topic", true, false, false, false, nil); err != nil {
		return closeWith(fmt.Errorf("declare consumer exchange: %w", err))
	}
	if err := channel.ExchangeDeclare(cfg.DeadExchange, "direct", true, false, false, false, nil); err != nil {
		return closeWith(fmt.Errorf("declare dead-letter exchange: %w", err))
	}
	if err := channel.ExchangeDeclare(cfg.RetryExchange, "direct", true, false, false, false, nil); err != nil {
		return closeWith(fmt.Errorf("declare retry exchange: %w", err))
	}
	if _, err := channel.QueueDeclare(cfg.DeadQueue, true, false, false, false, nil); err != nil {
		return closeWith(fmt.Errorf("declare dead-letter queue: %w", err))
	}
	if err := channel.QueueBind(cfg.DeadQueue, cfg.DeadKey, cfg.DeadExchange, false, nil); err != nil {
		return closeWith(fmt.Errorf("bind dead-letter queue: %w", err))
	}
	if _, err := channel.QueueDeclare(cfg.RetryQueue, true, false, false, false, amqp.Table{
		"x-message-ttl": int32(2000), "x-dead-letter-exchange": cfg.Exchange,
	}); err != nil {
		return closeWith(fmt.Errorf("declare retry queue: %w", err))
	}
	if err := channel.QueueBind(cfg.RetryQueue, cfg.RetryKey, cfg.RetryExchange, false, nil); err != nil {
		return closeWith(fmt.Errorf("bind retry queue: %w", err))
	}
	if _, err := channel.QueueDeclare(cfg.Queue, true, false, false, false, amqp.Table{
		"x-dead-letter-exchange": cfg.DeadExchange, "x-dead-letter-routing-key": cfg.DeadKey,
	}); err != nil {
		return closeWith(fmt.Errorf("declare %s queue: %w", cfg.Consumer, err))
	}
	for _, routingKey := range cfg.Bindings {
		if err := channel.QueueBind(cfg.Queue, routingKey, cfg.Exchange, false, nil); err != nil {
			return closeWith(fmt.Errorf("bind %s queue: %w", cfg.Consumer, err))
		}
	}
	if err := channel.Qos(10, 0, false); err != nil {
		return closeWith(fmt.Errorf("configure consumer QoS: %w", err))
	}
	if err := channel.Confirm(false); err != nil {
		return closeWith(fmt.Errorf("enable retry publisher confirms: %w", err))
	}
	confirmations := channel.NotifyPublish(make(chan amqp.Confirmation, 1))
	messages, err := channel.Consume(cfg.Queue, cfg.Consumer, false, false, false, false, nil)
	if err != nil {
		return closeWith(fmt.Errorf("consume notification queue: %w", err))
	}
	return &Consumer{channel: channel, messages: messages, confirmations: confirmations,
		retryExchange: cfg.RetryExchange, retryKey: cfg.RetryKey, name: cfg.Consumer}, nil
}

type Handler interface {
	Handle(context.Context, []byte) error
}

func (c *Consumer) Run(ctx context.Context, handler Handler, logger *slog.Logger, observers ...func(string)) error {
	var observe func(string)
	if len(observers) > 0 {
		observe = observers[0]
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, ok := <-c.messages:
			if !ok {
				return fmt.Errorf("%s delivery channel closed", c.name)
			}
			deliveryCtx := extractTrace(ctx, delivery.Headers)
			deliveryCtx, span := otel.Tracer(tracerName).Start(deliveryCtx, "rabbitmq.consume "+delivery.RoutingKey,
				trace.WithSpanKind(trace.SpanKindConsumer), trace.WithAttributes(attribute.String("messaging.system", "rabbitmq"), attribute.String("messaging.destination.name", delivery.RoutingKey)))
			err := handler.Handle(deliveryCtx, delivery.Body)
			if err == nil {
				span.End()
				if ackErr := delivery.Ack(false); ackErr != nil {
					return fmt.Errorf("ack %s event: %w", c.name, ackErr)
				}
				observeResult(observe, "success")
				continue
			}
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			permanent := errors.Is(err, domain.ErrInvalid)
			attempts := retryCount(delivery.Headers)
			if !permanent && attempts < maxDeliveries {
				if retryErr := c.retry(deliveryCtx, delivery, attempts+1); retryErr != nil {
					span.End()
					if nackErr := delivery.Nack(false, true); nackErr != nil {
						return fmt.Errorf("requeue %s after retry publish failure: %w", c.name, nackErr)
					}
					return fmt.Errorf("publish %s retry: %w", c.name, retryErr)
				}
				span.End()
				if ackErr := delivery.Ack(false); ackErr != nil {
					return fmt.Errorf("ack retried %s event: %w", c.name, ackErr)
				}
				observeResult(observe, "retry")
				continue
			}
			span.End()
			logger.ErrorContext(deliveryCtx, "consumer event dead-lettered", "consumer", c.name, "error", err, "attempts", attempts)
			if nackErr := delivery.Nack(false, false); nackErr != nil {
				return fmt.Errorf("nack %s event: %w", c.name, nackErr)
			}
			observeResult(observe, "dead_letter")
		}
	}
}

func (c *Consumer) retry(ctx context.Context, delivery amqp.Delivery, attempts int) error {
	headers := amqp.Table{}
	for key, value := range delivery.Headers {
		headers[key] = value
	}
	headers["x-retry-count"] = int32(attempts)
	headers = injectTrace(ctx, headers)
	if err := c.channel.PublishWithContext(ctx, c.retryExchange, c.retryKey, false, false, amqp.Publishing{
		ContentType: delivery.ContentType, DeliveryMode: amqp.Persistent, Timestamp: time.Now().UTC(), Headers: headers, Body: delivery.Body,
	}); err != nil {
		return err
	}
	return awaitConfirm(ctx, c.confirmations, "retry")
}

func retryCount(headers amqp.Table) int {
	switch value := headers["x-retry-count"].(type) {
	case int32:
		return int(value)
	case int64:
		return int(value)
	case int:
		return value
	default:
		return 0
	}
}

func observeResult(observe func(string), result string) {
	if observe != nil {
		observe(result)
	}
}

func (c *Consumer) Close() error { return c.channel.Close() }
