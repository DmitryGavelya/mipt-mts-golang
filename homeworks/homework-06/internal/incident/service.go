package incident

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"unicode/utf8"
)

type Store interface {
	Create(context.Context, Incident) error
	Get(context.Context, string) (Incident, error)
	Update(context.Context, string, func(*Incident) (*Event, error)) (Incident, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Create(ctx context.Context, title, service string) (Incident, error) {
	title = strings.TrimSpace(title)
	service = strings.TrimSpace(service)
	if count := utf8.RuneCountInString(title); count < 1 || count > 200 {
		return Incident{}, fmt.Errorf("%w: title must contain 1 to 200 characters", ErrInvalid)
	}
	if service == "" {
		return Incident{}, fmt.Errorf("%w: service is required", ErrInvalid)
	}

	state := Incident{ID: rand.Text(), Title: title, Service: service, Status: StatusOpen, Version: 1}
	if err := s.store.Create(ctx, state); err != nil {
		return Incident{}, err
	}
	return state, nil
}

func (s *Service) Get(ctx context.Context, id string) (Incident, error) {
	return s.store.Get(ctx, id)
}

func (s *Service) Assign(ctx context.Context, id, user string) (Incident, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		return Incident{}, fmt.Errorf("%w: assignee is required", ErrInvalid)
	}
	return s.store.Update(ctx, id, func(state *Incident) (*Event, error) {
		if state.Status == StatusResolved {
			return nil, fmt.Errorf("%w: incident is resolved", ErrFailedPrecondition)
		}
		if state.Assignee != user {
			state.Assignee = user
			state.Version++
		}
		return nil, nil
	})
}

func (s *Service) ChangeStatus(ctx context.Context, id, status string) (Incident, error) {
	switch status {
	case StatusOpen, StatusInvestigating, StatusResolved:
	default:
		return Incident{}, fmt.Errorf("%w: unknown status", ErrInvalid)
	}

	return s.store.Update(ctx, id, func(state *Incident) (*Event, error) {
		if status == state.Status {
			return nil, nil
		}
		switch {
		case state.Status == StatusOpen && status == StatusInvestigating:
			if state.Assignee == "" {
				return nil, fmt.Errorf("%w: assign an owner before investigating", ErrFailedPrecondition)
			}
		case state.Status == StatusInvestigating && status == StatusResolved:
		default:
			return nil, fmt.Errorf("%w: cannot change status from %s to %s", ErrFailedPrecondition, state.Status, status)
		}

		state.Status = status
		state.Version++
		if status != StatusResolved {
			return nil, nil
		}

		return &Event{
			ID:         state.ID + ":" + EventIncidentResolved,
			Type:       EventIncidentResolved,
			IncidentID: state.ID,
			Title:      state.Title,
			Service:    state.Service,
			Version:    state.Version,
		}, nil
	})
}
