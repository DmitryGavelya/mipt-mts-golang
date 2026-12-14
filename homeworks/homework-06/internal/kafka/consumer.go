package kafka

import (
	"context"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"

	"homework06/internal/incident"
)

type Handler interface {
	Handle(context.Context, incident.Event) error
}

type Consumer struct {
	client  *kgo.Client
	handler Handler
}

// NewConsumer настраивает consumer group без автоматического commit.
// В Run используйте PollRecords, затем вызовите handler.Handle для каждой записи.
// После успешной обработки вызовите CommitUncommittedOffsets.
// Перед выходом из Run вызовите AllowRebalance, иначе Close может ждать rebalance.
// Добавьте Close и вызывайте его из cmd при завершении приложения.
func NewConsumer(brokers []string, topic, group string, handler Handler) (*Consumer, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka consumer: %w", err)
	}

	return &Consumer{client: client, handler: handler}, nil
}
