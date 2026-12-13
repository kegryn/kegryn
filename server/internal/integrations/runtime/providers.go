package runtime

import (
	"context"

	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
)

func (c *Client) ListProviders(ctx context.Context) (*pb.ListProvidersResponse, error) {
	ctx, cancel, err := c.requestContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	return c.rpc.ListProviders(ctx, &pb.ListProvidersRequest{})
}

func (c *Client) CheckProvider(
	ctx context.Context,
	provider, key string,
	models []*pb.ModelSelection,
) (*pb.VerificationResponse, error) {
	ctx, cancel, err := c.requestContext(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	if len(models) == 0 {
		return c.rpc.VerifyCredential(ctx, &pb.VerifyCredentialRequest{
			Provider:   provider,
			Credential: key,
		})
	}
	return c.rpc.ValidateModel(ctx, &pb.ValidateModelRequest{
		Provider:   provider,
		Credential: key,
		Models:     models,
	})
}
