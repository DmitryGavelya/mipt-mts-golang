package interceptor

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"homework06/internal/requestid"
)

const requestIDKey = "x-request-id"

func RequestID(ctx context.Context, method string, req, reply any, conn *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if id := requestid.FromContext(ctx); id != "" {
		md, _ := metadata.FromOutgoingContext(ctx)
		if md == nil {
			md = metadata.MD{}
		}
		md.Set(requestIDKey, id)
		ctx = metadata.NewOutgoingContext(ctx, md)
	}
	return invoke(ctx, method, req, reply, conn, opts...)
}

func AccessLog(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handle grpc.UnaryHandler) (any, error) {
		start := time.Now()
		var id string
		if values := metadata.ValueFromIncomingContext(ctx, requestIDKey); len(values) > 0 {
			id = values[0]
			ctx = requestid.WithContext(ctx, id)
		}

		response, err := handle(ctx, req)
		logger.InfoContext(ctx, "grpc request", "request_id", id, "method", info.FullMethod, "code", status.Code(err).String(), "duration", time.Since(start))
		return response, err
	}
}
