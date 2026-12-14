package kafka

import (
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"
)

type Publisher struct {
	client *kgo.Client
	topic  string
}

// NewPublisher создаёт клиент с синхронным подтверждением записи.
// Добавьте Publish: сериализуйте событие, заполните kgo.Record и вызовите ProduceSync.
// Добавьте Close и вызывайте его из cmd при завершении приложения.
func NewPublisher(brokers []string, topic string) (*Publisher, error) {
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.AllowAutoTopicCreation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}

	return &Publisher{client: client, topic: topic}, nil
}
