package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"

	"homework06/internal/incident"
)

func (p *Publisher) Publish(ctx context.Context, event incident.Event) error {
	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event %s: %w", event.ID, err)
	}

	record := &kgo.Record{Topic: p.topic, Key: []byte(event.IncidentID), Value: value}
	if err := p.client.ProduceSync(ctx, record).FirstErr(); err != nil {
		return fmt.Errorf("publish event %s: %w", event.ID, err)
	}
	return nil
}

func (p *Publisher) Close() {
	p.client.Close()
}
