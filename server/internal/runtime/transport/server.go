package transport

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/platform/knowledge"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"google.golang.org/grpc"
)

// New authenticates the runtime and signaling adapter independently.
func New(
	ctx context.Context,
	control, media string,
	db *pgxpool.Pool,
	registry *metrics.Registry,
	payments *billing.Module,
	index *knowledge.Index,
) (*grpc.Server, error) {
	if !integration.ValidToken(control) || !integration.ValidToken(media) || control == media {
		return nil, errors.New("distinct control and media service tokens required")
	}
	server := grpc.NewServer(
		grpc.MaxRecvMsgSize(1024*1024),
		grpc.MaxSendMsgSize(1024*1024),
		grpc.ChainUnaryInterceptor(authenticate(control, media), observability.UnaryServer(registry)),
	)
	queries := sqlc.New(db)
	if db == nil || payments == nil {
		return nil, errors.New("missing runtime queries")
	}
	keys, err := authorization.NewKeys()
	if err != nil {
		return nil, err
	}
	gateway, err := tools.NewGateway(ctx, queries, keys, payments.Entitlements)
	if err != nil {
		return nil, err
	}
	runtimepb.RegisterControlPlaneServiceServer(server, &authorizationServer{
		db:            db,
		knowledge:     index,
		knowledgeRepo: knowledge.NewRepository(queries),
		authorizer:    authorization.NewService(db, payments.Usage, keys, payments.Entitlements),
		gateway:       gateway,
	})
	return server, nil
}

// Shutdown drains admitted RPCs until the deadline, then cancels them.
func Shutdown(ctx context.Context, server *grpc.Server) {
	done := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		server.Stop()
		<-done
	}
}
