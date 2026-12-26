package qdrant

import (
	"context"
	"fmt"

	sdk "github.com/qdrant/go-client/qdrant"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// EnsureCollection prepares the index for one embedding model version.
func (c *Client) EnsureCollection(ctx context.Context) error {
	info, err := c.sdk.GetCollectionInfo(ctx, c.collection)
	if status.Code(err) == codes.NotFound {
		createErr := c.sdk.CreateCollection(ctx, &sdk.CreateCollection{
			CollectionName: c.collection,
			VectorsConfig: sdk.NewVectorsConfig(&sdk.VectorParams{
				Size: c.dimensions, Distance: sdk.Distance_Cosine,
			}),
		})
		if createErr != nil && status.Code(createErr) != codes.AlreadyExists {
			return fmt.Errorf("create Qdrant collection: %w", createErr)
		}
		info, err = c.sdk.GetCollectionInfo(ctx, c.collection)
	}
	if err != nil {
		return fmt.Errorf("get Qdrant collection: %w", err)
	}

	vector := info.GetConfig().GetParams().GetVectorsConfig().GetParams()
	if vector.GetSize() != c.dimensions || vector.GetDistance() != sdk.Distance_Cosine {
		return fmt.Errorf("Qdrant collection %q has incompatible vector settings", c.collection)
	}
	for _, field := range []string{organizationField, knowledgeField, sourceField, revisionField} {
		if index, exists := info.GetPayloadSchema()[field]; exists {
			if index.GetDataType() != sdk.PayloadSchemaType_Keyword {
				return fmt.Errorf("Qdrant payload index %q must use the keyword type", field)
			}
			continue
		}
		result, err := c.sdk.CreateFieldIndex(ctx, &sdk.CreateFieldIndexCollection{
			CollectionName: c.collection,
			FieldName:      field,
			FieldType:      sdk.PtrOf(sdk.FieldType_FieldTypeKeyword),
			Wait:           sdk.PtrOf(true),
		})
		if err := completed("create Qdrant payload index", result, err); err != nil {
			return err
		}
	}
	return nil
}

func completed(operation string, result *sdk.UpdateResult, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	if result.GetStatus() != sdk.UpdateStatus_Completed {
		return fmt.Errorf("%s: Qdrant did not confirm completion", operation)
	}
	return nil
}
