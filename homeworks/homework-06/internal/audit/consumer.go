package audit

import (
	"context"
	"errors"

	"homework06/internal/incident"
)

type Store interface {
	Record(context.Context, incident.Event) error
}

type Consumer struct {
	store Store
}

func NewConsumer(store Store) *Consumer {
	return &Consumer{store: store}
}

func (c *Consumer) Handle(ctx context.Context, event incident.Event) error {
	if event.Type != incident.EventIncidentResolved {
		return nil
	}
	if event.ID == "" || event.IncidentID == "" || event.Version == 0 {
		return errors.New("invalid incident.resolved event")
	}
	return c.store.Record(ctx, event)
}
