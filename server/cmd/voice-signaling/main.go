// The signaling adapter shares OpenSIPS's network namespace. Its SIP socket
// is loopback-only. All control-plane traffic uses the media-controller role.
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	integration "github.com/kegryn/kegryn/server/internal/integrations/runtime"
	"github.com/kegryn/kegryn/server/internal/runtime/signaling"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	cfg := integration.DefaultConfig("server:8091")
	cfg.ServerName = "server"
	cfg.CertFile = "/run/media/controller.pem"
	cfg.KeyFile = cfg.CertFile
	cfg.CAFile = "/run/media/ca.crt"
	conn, err := integration.NewMediaController(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	controller := pb.NewMediaControlServiceClient(conn)
	if err := signaling.Serve(ctx, controller); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
