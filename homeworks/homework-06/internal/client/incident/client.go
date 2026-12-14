package incident

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	incidentv1 "homework06/gen/incident/v1"
	"homework06/internal/contract"
	"homework06/internal/interceptor"
)

type Client struct {
	conn *grpc.ClientConn
	rpc  incidentv1.IncidentServiceClient
}

func New(address string) (*Client, error) {
	conn, err := grpc.NewClient(address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(interceptor.RequestID),
	)
	if err != nil {
		return nil, fmt.Errorf("create incident grpc client: %w", err)
	}
	return &Client{conn: conn, rpc: incidentv1.NewIncidentServiceClient(conn)}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) Create(ctx context.Context, title, service string) (*contract.Incident, error) {
	return response(c.rpc.CreateIncident(ctx, &incidentv1.CreateIncidentRequest{Title: title, Service: service}))
}

func (c *Client) Get(ctx context.Context, id string) (*contract.Incident, error) {
	return response(c.rpc.GetIncident(ctx, &incidentv1.GetIncidentRequest{Id: id}))
}

func (c *Client) Assign(ctx context.Context, id, user string) (*contract.Incident, error) {
	return response(c.rpc.AssignIncident(ctx, &incidentv1.AssignIncidentRequest{Id: id, User: user}))
}

func (c *Client) ChangeStatus(ctx context.Context, id, next string) (*contract.Incident, error) {
	return response(c.rpc.ChangeStatus(ctx, &incidentv1.ChangeStatusRequest{Id: id, Status: next}))
}

func response(state *incidentv1.Incident, err error) (*contract.Incident, error) {
	if err != nil {
		rpcStatus := status.Convert(err)
		message := "internal server error"
		switch rpcStatus.Code() {
		case codes.InvalidArgument, codes.NotFound, codes.FailedPrecondition:
			message = rpcStatus.Message()
		case codes.Unavailable:
			message = "incident service unavailable"
		case codes.DeadlineExceeded:
			message = "request timeout"
		}
		return nil, &contract.Error{Code: rpcStatus.Code().String(), Message: message}
	}

	return &contract.Incident{
		ID: state.GetId(), Title: state.GetTitle(), Service: state.GetService(),
		Status: state.GetStatus(), Assignee: state.GetAssignee(), Version: state.GetVersion(),
	}, nil
}
