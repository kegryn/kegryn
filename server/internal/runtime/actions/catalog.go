// Package actions exposes operator-registered, tenant-scoped HTTPS actions.
// Only the public name and description travel to the voice worker.
package actions

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/runtime/authorization"
)

type Database interface {
	sqlc.DBTX
	Begin(context.Context) (pgx.Tx, error)
}

type connector struct {
	Organization uuid.UUID `json:"organization_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Region       string    `json:"region"`
	URL          string    `json:"url"`
	Secret       string    `json:"secret"`
}

// Changing destination, description or region requires an explicit new grant.
// Rotating the shared signing secret does not.
func (c connector) binding() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.Region+"\x00"+c.URL+"\x00"+c.Description)))
}

type key struct {
	org  uuid.UUID
	name string
}

type Service struct {
	region  string
	db      Database
	queries *sqlc.Queries
	catalog map[key]connector
	client  *http.Client
	keys    *authorization.Keys
}

var namePattern = regexp.MustCompile(`^ext_[a-z][a-z0-9_]{0,47}$`)

func New(db Database, path, region string) (*Service, error) {
	s := &Service{
		region:  region,
		db:      db,
		queries: sqlc.New(db),
		catalog: make(map[key]connector),
		client: &http.Client{
			Timeout:       4 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []connector
	if json.Unmarshal(data, &items) != nil || region == "" {
		return nil, errors.New("invalid action registry or missing data region")
	}
	for _, c := range items {
		u, err := url.Parse(c.URL)
		k := key{c.Organization, c.Name}
		_, duplicate := s.catalog[k]
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			c.Organization == uuid.Nil || !namePattern.MatchString(c.Name) || len(c.Description) < 1 || len(c.Description) > 512 ||
			c.Region != region || len(c.Secret) < 32 || duplicate {
			return nil, errors.New("invalid, out-of-region or duplicate action")
		}
		s.catalog[k] = c
	}
	s.keys, err = authorization.NewKeys()
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) Definitions(ctx context.Context, org, session uuid.UUID) ([]*pb.ExternalAction, error) {
	if len(s.catalog) == 0 {
		return nil, nil
	}
	rows, err := s.queries.ListSessionActions(ctx, sqlc.ListSessionActionsParams{
		OrganizationID: org, SessionID: session, Region: s.region,
	})
	if err != nil {
		return nil, err
	}
	result := make([]*pb.ExternalAction, 0, len(rows))
	for _, row := range rows {
		if c, ok := s.catalog[key{org, row.Name}]; ok && c.binding() == row.Binding {
			result = append(result, &pb.ExternalAction{Name: c.Name, Description: c.Description})
		}
	}
	return result, nil
}
