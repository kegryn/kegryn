package billing

import (
	"context"
	"sync"
	"time"
)

// Independent loops keep Paddle recovery latency off the wallet scan path.
func (m *Module) Serve(ctx context.Context, report func(error)) {
	var wg sync.WaitGroup
	run := func(interval time.Duration, job func(context.Context) error) {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for ctx.Err() == nil {
			if err := job(ctx); err != nil && ctx.Err() == nil {
				report(err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}
	wg.Add(2)
	go run(5*time.Second, m.Automation.Run)
	go run(time.Minute, func(ctx context.Context) error { return m.Recovery.Recover(ctx, m.client) })
	wg.Wait()
}
