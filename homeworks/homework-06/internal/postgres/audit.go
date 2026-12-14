package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"homework06/internal/incident"
)

type AuditStore struct {
	db *sql.DB
}

func NewAuditStore(db *sql.DB) *AuditStore {
	return &AuditStore{db: db}
}

func (s *AuditStore) Record(ctx context.Context, event incident.Event) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO incident_audit (event_id, incident_id, version)
		VALUES ($1, $2, $3) ON CONFLICT (event_id) DO NOTHING
	`, event.ID, event.IncidentID, event.Version)
	if err != nil {
		return fmt.Errorf("record incident audit: %w", err)
	}
	return nil
}
