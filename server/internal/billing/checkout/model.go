package checkout

import (
	"context"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kegryn/kegryn/server/internal/billing/plans"
)

type Request struct {
	Plan plans.Code `json:"plan"`
}

type Provider interface {
	GetTransaction(context.Context, *sdk.GetTransactionRequest) (*sdk.Transaction, error)
	CreateTransaction(context.Context, *sdk.CreateTransactionRequest) (*sdk.Transaction, error)
}

type Service struct {
	DB       *pgxpool.Pool
	Provider Provider
	Catalog  *plans.Catalog
}
