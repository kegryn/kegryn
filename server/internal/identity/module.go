package identity

import (
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/identity/users"
)

type Module struct {
	Users UsersModule
}

type UsersModule struct {
	Repository *users.Repository
	Service    *users.Service
	Handler    *users.Handler
}

func New(queries *sqlc.Queries) *Module {
	usersRepository := users.NewRepository(queries)
	usersService := users.NewService(usersRepository)

	return &Module{
		Users: UsersModule{
			Repository: usersRepository,
			Service:    usersService,
			Handler:    users.NewHandler(usersService),
		},
	}
}
