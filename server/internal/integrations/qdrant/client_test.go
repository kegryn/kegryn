package qdrant

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRevisionSearchIsolation(t *testing.T) {
	address := os.Getenv("QDRANT_TEST_ADDRESS")
	if address == "" {
		t.Skip("set QDRANT_TEST_ADDRESS to test against Qdrant")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client, err := New(Config{
		Address: address, Collection: "kegryn_test_" + uuid.NewString(), Dimensions: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Qdrant client: %v", err)
		}
	})
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.sdk.DeleteCollection(cleanupCtx, client.collection); err != nil {
			t.Errorf("delete test collection: %v", err)
		}
	}()

	if err := client.HealthCheck(ctx); err != nil {
		t.Fatal(err)
	}
	active := Revision{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	if err := client.DeleteRevision(ctx, active); err != nil {
		t.Fatalf("delete revision before the collection exists: %v", err)
	}
	for range 2 {
		if err := client.EnsureCollection(ctx); err != nil {
			t.Fatal(err)
		}
	}

	stale := active
	stale.RevisionID = uuid.New()
	foreign := Revision{uuid.New(), uuid.New(), uuid.New(), uuid.New()}
	vector := []float32{1, 0, 0}
	for _, revision := range []Revision{active, stale, foreign} {
		if err := client.Upsert(
			ctx,
			revision,
			[]Chunk{{Index: 0, Text: "old text", Vector: vector}},
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.Upsert(
		ctx,
		active,
		[]Chunk{{Index: 0, Text: "updated text", Vector: vector}},
	); err != nil {
		t.Fatal(err)
	}

	results, err := client.Search(
		ctx,
		active.OrganizationID,
		[]uuid.UUID{active.RevisionID, foreign.RevisionID},
		vector,
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].RevisionID != active.RevisionID || results[0].Text != "updated text" {
		t.Fatalf("expected only the updated active revision, got %+v", results)
	}

	for range 2 {
		if err := client.DeleteRevision(ctx, active); err != nil {
			t.Fatal(err)
		}
	}
	results, err = client.Search(
		ctx,
		active.OrganizationID,
		[]uuid.UUID{active.RevisionID, stale.RevisionID},
		vector,
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].RevisionID != stale.RevisionID {
		t.Fatalf("expected only the remaining revision, got %+v", results)
	}
}
