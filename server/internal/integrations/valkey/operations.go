package valkey

import (
	"context"

	"github.com/kegryn/kegryn/server/internal/observability"
	valkeygo "github.com/valkey-io/valkey-go"
	"go.opentelemetry.io/otel/trace"
)

type observedClient struct {
	valkeygo.Client
}

func (c observedClient) Do(ctx context.Context, cmd valkeygo.Completed) valkeygo.ValkeyResult {
	// Commands are recycled after Do. Only inspect the verb before dispatch.
	verb := "OTHER"
	if args := cmd.Commands(); len(args) > 0 {
		switch args[0] {
		case "GET",
			"SET",
			"DEL",
			"EXISTS",
			"PING",
			"SCAN",
			"EVAL",
			"EVALSHA",
			"HGETALL",
			"ZCARD",
			"ZREMRANGEBYSCORE":
			verb = args[0]
		}
	}
	ctx, end := observability.Begin(ctx, "valkey", verb, trace.SpanKindClient)
	result := c.Client.Do(ctx, cmd)
	end(commandError(result))
	return result
}

func commandError(result valkeygo.ValkeyResult) error {
	err := result.Error()
	if valkeygo.IsValkeyNil(err) {
		return nil
	}
	return err
}

func (c observedClient) DoMulti(ctx context.Context, cmds ...valkeygo.Completed) []valkeygo.ValkeyResult {
	ctx, end := observability.Begin(ctx, "valkey", "pipeline", trace.SpanKindClient)
	results := c.Client.DoMulti(ctx, cmds...)
	var err error
	for _, result := range results {
		if err = commandError(result); err != nil {
			break
		}
	}
	end(err)
	return results
}
