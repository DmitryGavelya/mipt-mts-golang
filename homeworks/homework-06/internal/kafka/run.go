package kafka

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"homework06/internal/incident"
)

func (c *Consumer) Run(ctx context.Context, logger *slog.Logger) {
	defer c.client.AllowRebalance()

	for ctx.Err() == nil {
		fetches := c.client.PollRecords(ctx, 1)
		if ctx.Err() != nil {
			return
		}

		fetches.EachError(func(topic string, partition int32, err error) {
			logger.Warn("kafka fetch failed", "topic", topic, "partition", partition, "error", err)
		})
		fetches.EachRecord(func(record *kgo.Record) {
			c.handleRecord(ctx, logger, record)
		})
		c.client.AllowRebalance()

		if len(fetches.Errors()) != 0 {
			waitToRetry(ctx)
		}
	}
}

func (c *Consumer) handleRecord(ctx context.Context, logger *slog.Logger, record *kgo.Record) {
	var event incident.Event
	decodeErr := json.Unmarshal(record.Value, &event)

	for ctx.Err() == nil {
		err := decodeErr
		if err == nil {
			attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
			err = c.handler.Handle(attempt, event)
			cancel()
		}
		if err == nil {
			commit, cancel := context.WithTimeout(ctx, 3*time.Second)
			err = c.client.CommitUncommittedOffsets(commit)
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Warn("kafka offset commit failed", "error", err)
			}
			return
		}
		if ctx.Err() == nil {
			logger.Warn("kafka record handling failed", "topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "event_id", event.ID, "error", err)
			waitToRetry(ctx)
		}
	}
}

func waitToRetry(ctx context.Context) {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func (c *Consumer) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = c.client.LeaveGroupContext(ctx)
	c.client.Close()
}
