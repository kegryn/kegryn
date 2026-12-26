package transport

import (
	"context"
	"errors"
	"math"

	"github.com/google/uuid"
	pb "github.com/kegryn/kegryn/server/gen/kegryn/runtime"
	"github.com/kegryn/kegryn/server/internal/platform/knowledge"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *authorizationServer) SearchKnowledge(
	ctx context.Context,
	req *pb.SearchKnowledgeRequest,
) (*pb.SearchKnowledgeResponse, error) {
	session, sessionErr := uuid.Parse(req.GetSessionId())
	instance, instanceErr := uuid.Parse(req.GetInstanceId())
	generation := req.GetGeneration()
	if sessionErr != nil || instanceErr != nil || session == uuid.Nil || instance == uuid.Nil ||
		generation == 0 || generation > math.MaxInt64 {
		return nil, denied
	}
	if s.knowledge == nil {
		return nil, unavailable
	}

	results, err := s.knowledge.Search(ctx, s.knowledgeRepo, knowledge.LiveSession{
		ID: session, InstanceID: instance, Generation: int64(generation),
	}, req.GetQuery())
	if errors.Is(err, knowledge.ErrSessionInactive) {
		return nil, denied
	}
	if errors.Is(err, knowledge.ErrInvalidQuery) {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err != nil {
		return nil, unavailable
	}

	response := &pb.SearchKnowledgeResponse{}
	for _, result := range results {
		response.Excerpts = append(response.Excerpts, &pb.KnowledgeExcerpt{
			SourceId: result.SourceID.String(), Text: result.Text,
		})
	}
	return response, nil
}
