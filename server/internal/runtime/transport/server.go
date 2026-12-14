package transport

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	runtimepb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/billing"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/observability"
	"github.com/kegryn/kegryn/server/internal/observability/metrics"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
	"github.com/kegryn/kegryn/server/internal/runtime/tools"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// New constructs the private control-plane listener. TLS material is reloaded
// on each handshake so renewed managed certificates are used on reconnect.
func New(caFile, identityFile string, db *pgxpool.Pool, registry *metrics.Registry, payments *billing.Module) (*grpc.Server, error) {
	load := func() (*tls.Config, error) {
		ca, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(ca) {
			return nil, errors.New("invalid runtime CA")
		}
		pair, err := tls.LoadX509KeyPair(identityFile, identityFile)
		if err != nil {
			return nil, err
		}
		return &tls.Config{
			MinVersion:   tls.VersionTLS13,
			Certificates: []tls.Certificate{pair},
			ClientCAs:    roots,
			ClientAuth:   tls.RequireAndVerifyClientCert,
			NextProtos:   []string{"h2"},
		}, nil
	}
	cfg, err := load()
	if err != nil {
		return nil, err
	}
	cfg.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) {
		return load()
	}
	server := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(cfg)),
		grpc.MaxRecvMsgSize(1024*1024),
		grpc.MaxSendMsgSize(1024*1024),
		grpc.ChainUnaryInterceptor(observability.UnaryServer(registry), authenticate),
	)
	queries := sqlc.New(db)
	if db == nil || payments == nil {
		return nil, errors.New("missing runtime queries")
	}
	keys, err := authorization.NewKeys()
	if err != nil {
		return nil, err
	}
	runtimepb.RegisterControlPlaneServiceServer(server, &authorizationServer{
		db:         db,
		authorizer: authorization.NewService(db, payments.Usage, keys, payments.Entitlements),
		gateway:    tools.NewGateway(queries, keys, payments.Entitlements),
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

// Listen binds the private control-plane port.
func Listen(address string) (net.Listener, error) {
	return net.Listen("tcp", address)
}
