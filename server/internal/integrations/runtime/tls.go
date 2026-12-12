package runtime

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"

	"google.golang.org/grpc/credentials"
)

// Read the managed files on every handshake so reconnects pick up renewals.
type fileTransportCredentials struct {
	config Config
}

func (c *fileTransportCredentials) ClientHandshake(ctx context.Context, authority string, conn net.Conn) (net.Conn, credentials.AuthInfo, error) {
	cfg, err := c.loadTLSConfig()
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return credentials.NewTLS(cfg).ClientHandshake(ctx, authority, conn)
}

func (c *fileTransportCredentials) ServerHandshake(net.Conn) (net.Conn, credentials.AuthInfo, error) {
	return nil, nil, errors.New("runtime TLS credentials are client-only")
}

func (c *fileTransportCredentials) Info() credentials.ProtocolInfo {
	return credentials.ProtocolInfo{SecurityProtocol: "tls", SecurityVersion: "1.3", ServerName: c.config.ServerName}
}

func (c *fileTransportCredentials) Clone() credentials.TransportCredentials {
	clone := *c
	return &clone
}

func (c *fileTransportCredentials) OverrideServerName(name string) error {
	c.config.ServerName = name
	return nil
}

func (c *fileTransportCredentials) loadTLSConfig() (*tls.Config, error) {
	cfg := c.config
	ca, err := os.ReadFile(cfg.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read runtime CA: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("runtime CA contains no valid certificates")
	}

	certPEM, err := os.ReadFile(cfg.CertFile)
	if err != nil {
		return nil, fmt.Errorf("read runtime client certificate: %w", err)
	}
	keyPEM := certPEM
	if cfg.KeyFile != cfg.CertFile {
		keyPEM, err = os.ReadFile(cfg.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("read runtime client key: %w", err)
		}
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("load runtime client certificate: %w", err)
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      roots,
		Certificates: []tls.Certificate{cert},
		ServerName:   cfg.ServerName,
	}, nil
}
