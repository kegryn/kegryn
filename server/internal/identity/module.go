package identity

import (
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

type Module struct {
	Users *users.Service
}

func New(queries *sqlc.Queries) *Module {
	repository := users.NewRepository(queries)
	return &Module{Users: users.NewService(repository)}
}
