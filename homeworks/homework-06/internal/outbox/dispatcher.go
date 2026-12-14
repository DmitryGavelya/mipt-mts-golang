package outbox

import (
	"context"
	"log/slog"
	"time"

	"homework06/internal/incident"
)

type Queue interface {
	DeliverNext(context.Context, func(context.Context, incident.Event) error) (bool, error)
}

type Publisher interface {
	Publish(context.Context, incident.Event) error
}

type Dispatcher struct {
	queue     Queue
	publisher Publisher
	logger    *slog.Logger
}

func NewDispatcher(queue Queue, publisher Publisher, logger *slog.Logger) *Dispatcher {
	return &Dispatcher{queue: queue, publisher: publisher, logger: logger}
}

func (d *Dispatcher) Run(ctx context.Context) {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
		delivered, err := d.queue.DeliverNext(attempt, d.publisher.Publish)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if delivered {
			continue
		}

		delay := 200 * time.Millisecond
		if err != nil {
			d.logger.Warn("outbox delivery failed", "error", err)
			delay = time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
