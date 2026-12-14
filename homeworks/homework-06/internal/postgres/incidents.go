package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"homework06/internal/incident"
)

type IncidentStore struct {
	db *sql.DB
}

func NewIncidentStore(db *sql.DB) *IncidentStore {
	return &IncidentStore{db: db}
}

func (s *IncidentStore) Create(ctx context.Context, state incident.Incident) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO incidents (id, title, service, status, assignee, version)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, state.ID, state.Title, state.Service, state.Status, state.Assignee, state.Version)
	if err != nil {
		return fmt.Errorf("insert incident: %w", err)
	}
	return nil
}

const selectIncident = `SELECT id, title, service, status, assignee, version FROM incidents WHERE id = $1`

func readIncident(row *sql.Row) (incident.Incident, error) {
	var state incident.Incident
	err := row.Scan(&state.ID, &state.Title, &state.Service, &state.Status, &state.Assignee, &state.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return incident.Incident{}, incident.ErrNotFound
	}
	if err != nil {
		return incident.Incident{}, fmt.Errorf("read incident: %w", err)
	}
	return state, nil
}

func (s *IncidentStore) Get(ctx context.Context, id string) (incident.Incident, error) {
	return readIncident(s.db.QueryRowContext(ctx, selectIncident, id))
}

func (s *IncidentStore) Update(ctx context.Context, id string, change func(*incident.Incident) (*incident.Event, error)) (incident.Incident, error) {
	var state incident.Incident
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		current, err := readIncident(tx.QueryRowContext(ctx, selectIncident+" FOR UPDATE", id))
		if err != nil {
			return err
		}
		state = current
		event, err := change(&state)
		if err != nil {
			return err
		}
		if state != current {
			_, err = tx.ExecContext(ctx, `
				UPDATE incidents SET status = $2, assignee = $3, version = $4, updated_at = now()
				WHERE id = $1
			`, state.ID, state.Status, state.Assignee, state.Version)
			if err != nil {
				return fmt.Errorf("update incident: %w", err)
			}
		}
		if event != nil {
			return enqueue(ctx, tx, *event)
		}
		return nil
	})
	if err != nil {
		return incident.Incident{}, err
	}
	return state, nil
}
