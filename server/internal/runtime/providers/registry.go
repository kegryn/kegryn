package providers

import (
	"context"
	"sync/atomic"

	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/pkg/apperror"
)

type Registry interface {
	ListProviders(context.Context) (*pb.ListProvidersResponse, error)
	CheckProvider(context.Context, string, string, []*pb.ModelSelection) (*pb.VerificationResponse, error)
}

type registryPool struct {
	workers []Registry
	next    atomic.Uint64
}

// Provisioning does not consume voice capacity. Avoid replaying checks on
// another worker after a timeout, since a provider may have opened a stream.
func (p *registryPool) worker() (Registry, error) {
	if len(p.workers) == 0 {
		return nil, apperror.NewServiceUnavailable("runtime registry unavailable", nil)
	}
	return p.workers[(p.next.Add(1)-1)%uint64(len(p.workers))], nil
}

func (s *Service) Catalog(ctx context.Context) ([]Provider, error) {
	worker, err := s.registry.worker()
	if err != nil {
		return nil, err
	}
	response, err := worker.ListProviders(ctx)
	if err != nil {
		return nil, apperror.NewServiceUnavailable("runtime registry unavailable", nil)
	}
	result := make([]Provider, 0, len(response.GetProviders()))
	for _, item := range response.GetProviders() {
		result = append(result, Provider{
			Name:                   item.GetName(),
			Roles:                  item.GetRoles(),
			CredentialVerification: item.GetCredentialVerification(),
			ModelValidation:        item.GetModelValidation(),
		})
	}
	return result, nil
}

var errRejectedCredential = apperror.NewBadRequest("provider rejected credential or permissions")

func (s *Service) verify(
	ctx context.Context,
	provider, key string,
	models []sqlc.ListCredentialModelsRow,
) error {
	worker, err := s.registry.worker()
	if err != nil {
		return err
	}
	selections := make([]*pb.ModelSelection, 0, len(models))
	for _, m := range models {
		selections = append(selections, &pb.ModelSelection{Role: m.Role, Model: m.Model})
	}
	response, err := worker.CheckProvider(ctx, provider, key, selections)
	if err != nil {
		return apperror.NewServiceUnavailable("provider verification unavailable", nil)
	}
	switch response.GetResult() {
	case pb.VerificationResponse_RESULT_VERIFIED:
		return nil
	case pb.VerificationResponse_RESULT_CREDENTIAL_REJECTED:
		return errRejectedCredential
	case pb.VerificationResponse_RESULT_MODEL_UNAVAILABLE:
		return apperror.NewBadRequest("model unavailable for this credential or pipeline stage")
	case pb.VerificationResponse_RESULT_UNSUPPORTED:
		return apperror.NewBadRequest("provider or verification capability unsupported")
	default:
		return apperror.NewServiceUnavailable("provider verification unavailable", nil)
	}
}
