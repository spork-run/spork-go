package spork

import (
	"context"
	"sync"
)

// BatchResult holds the outcome of one item executed by BatchSettled.
type BatchResult[R any] struct {
	Value R
	Err   error
}

// Batch runs worker across items with bounded concurrency while preserving output order.
// It stops dispatching new items on the first worker error or context cancellation.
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
	runCtx, cancel := context.WithCancel(ctx)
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
				if runCtx.Err() != nil {
					return
				}
				res, err := worker(runCtx, items[idx])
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// BatchSettled runs worker across items with bounded concurrency, preserving every
// item's value or error so one failure never discards previously succeeded results.
func BatchSettled[T any, R any](ctx context.Context, items []T, concurrency int, worker func(context.Context, T) (R, error)) []BatchResult[R] {
	if len(items) == 0 {
		return []BatchResult[R]{}
	}
	if concurrency < 1 {
		concurrency = 8
	}
	if concurrency > len(items) {
		concurrency = len(items)
	}
	results := make([]BatchResult[R], len(items))
	jobs := make(chan int, len(items))
	for i := range items {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if err := ctx.Err(); err != nil {
					results[idx] = BatchResult[R]{Err: err}
					continue
				}
				res, err := worker(ctx, items[idx])
				results[idx] = BatchResult[R]{Value: res, Err: err}
			}
		}()
	}
	wg.Wait()
	return results
}
