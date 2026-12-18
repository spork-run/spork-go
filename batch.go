package spork

import (
	"context"
	"sync"
)

// Batch runs worker across items with bounded concurrency while preserving output order.
func Batch[T any, R any](ctx context.Context, items []T, concurrency int, worker func(context.Context, T) (R, error)) ([]R, error) {
	if len(items) == 0 {
		return []R{}, nil
	}
	if concurrency < 1 {
		concurrency = 8
	}
	if concurrency > len(items) {
		concurrency = len(items)
	}
	results := make([]R, len(items))
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan int, len(items))
	for i := range items {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				res, err := worker(ctx, items[idx])
				if err != nil {
					errOnce.Do(func() {
						firstErr = err
						cancel()
					})
					return
				}
				results[idx] = res
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	return results, nil
}
