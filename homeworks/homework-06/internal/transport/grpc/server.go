package grpcapi

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	incidentv1 "homework06/gen/incident/v1"
	"homework06/internal/incident"
	"homework06/internal/requestid"
)

type Server struct {
	incidentv1.UnimplementedIncidentServiceServer
	service *incident.Service
	logger  *slog.Logger
}

func NewServer(service *incident.Service, logger *slog.Logger) *Server {
	return &Server{service: service, logger: logger}
}

func (s *Server) CreateIncident(ctx context.Context, req *incidentv1.CreateIncidentRequest) (*incidentv1.Incident, error) {
	state, err := s.service.Create(ctx, req.GetTitle(), req.GetService())
	return s.response(ctx, state, err)
}

func (s *Server) GetIncident(ctx context.Context, req *incidentv1.GetIncidentRequest) (*incidentv1.Incident, error) {
	state, err := s.service.Get(ctx, req.GetId())
	return s.response(ctx, state, err)
}

func (s *Server) AssignIncident(ctx context.Context, req *incidentv1.AssignIncidentRequest) (*incidentv1.Incident, error) {
	state, err := s.service.Assign(ctx, req.GetId(), req.GetUser())
	return s.response(ctx, state, err)
}

func (s *Server) ChangeStatus(ctx context.Context, req *incidentv1.ChangeStatusRequest) (*incidentv1.Incident, error) {
	state, err := s.service.ChangeStatus(ctx, req.GetId(), req.GetStatus())
	return s.response(ctx, state, err)
}

func (s *Server) response(ctx context.Context, state incident.Incident, err error) (*incidentv1.Incident, error) {
	switch {
	case err == nil:
		return &incidentv1.Incident{
			Id: state.ID, Title: state.Title, Service: state.Service,
			Status: state.Status, Assignee: state.Assignee, Version: state.Version,
		}, nil
	case errors.Is(err, incident.ErrInvalid):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, incident.ErrNotFound):
		return nil, status.Error(codes.NotFound, incident.ErrNotFound.Error())
	case errors.Is(err, incident.ErrFailedPrecondition):
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, context.DeadlineExceeded), errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, status.Error(codes.DeadlineExceeded, "request timeout")
	case errors.Is(err, context.Canceled), errors.Is(ctx.Err(), context.Canceled):
		return nil, status.Error(codes.Canceled, "request canceled")
	default:
		s.logger.ErrorContext(ctx, "incident operation failed", "request_id", requestid.FromContext(ctx), "error", err)
		return nil, status.Error(codes.Internal, "internal server error")
	}
}
