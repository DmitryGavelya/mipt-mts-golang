package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"homework06/internal/incident"
)

type Outbox struct {
	db *sql.DB
}

func NewOutbox(db *sql.DB) *Outbox {
	return &Outbox{db: db}
}

func MigrateSchema(ctx context.Context, db *sql.DB) error {
	return withTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(601293014)"); err != nil {
			return fmt.Errorf("lock schema migration: %w", err)
		}
		if err := Migrate(ctx, db); err != nil {
			return err
		}
		return migrateOutbox(ctx, tx)
	})
}

func migrateOutbox(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS incident_outbox (
			event_id TEXT PRIMARY KEY,
			event_type TEXT NOT NULL,
			incident_id TEXT NOT NULL,
			title TEXT NOT NULL,
			service TEXT NOT NULL,
			version BIGINT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX IF NOT EXISTS incident_outbox_order ON incident_outbox (created_at, event_id);
	`)
	if err != nil {
		return fmt.Errorf("migrate outbox: %w", err)
	}
	return nil
}

func enqueue(ctx context.Context, tx *sql.Tx, event incident.Event) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO incident_outbox (event_id, event_type, incident_id, title, service, version)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, event.ID, event.Type, event.IncidentID, event.Title, event.Service, event.Version)
	if err != nil {
		return fmt.Errorf("store outbox event: %w", err)
	}
	return nil
}

func (o *Outbox) DeliverNext(ctx context.Context, publish func(context.Context, incident.Event) error) (bool, error) {
	delivered := false
	err := withTx(ctx, o.db, func(tx *sql.Tx) error {
		var event incident.Event
		err := tx.QueryRowContext(ctx, `
			SELECT event_id, event_type, incident_id, title, service, version
			FROM incident_outbox ORDER BY created_at, event_id LIMIT 1 FOR UPDATE SKIP LOCKED
		`).Scan(&event.ID, &event.Type, &event.IncidentID, &event.Title, &event.Service, &event.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read outbox event: %w", err)
		}
		if err := publish(ctx, event); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM incident_outbox WHERE event_id = $1", event.ID); err != nil {
			return fmt.Errorf("delete outbox event: %w", err)
		}
		delivered = true
		return nil
	})
	return delivered && err == nil, err
}
