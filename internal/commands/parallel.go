// Package commands implements one function per CLI command. Read-only work over several
// files runs concurrently through runParallel, while every path that rewrites an encrypted
// file runs sequentially, because a partial failure has to name exactly which files changed
// and which did not, and a concurrent implementation has no such order to report.
package commands

import (
	"fmt"
	"runtime"
	"sync"
)

type parallelResult struct {
	Index  int
	Label  string
	Output string
	Data   interface{}
	Err    error
}

func runParallel(count int, task func(i int) (string, interface{}, error)) []parallelResult {
	workers := runtime.NumCPU()
	if workers > count {
		workers = count
	}
	if workers < 1 {
		workers = 1
	}

	results := make([]parallelResult, count)
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup

	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			out, data, err := task(idx)
			results[idx] = parallelResult{Index: idx, Output: out, Data: data, Err: err}
		}(i)
	}

	wg.Wait()
	return results
}

func collectErrors(results []parallelResult) error {
	var errs []string
	for _, r := range results {
		if r.Err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", r.Label, r.Err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%d error(s):\n%s", len(errs), joinLines(errs))
	}
	return nil
}

func joinLines(lines []string) string {
	result := ""
	for i, l := range lines {
		if i > 0 {
			result += "\n"
		}
		result += "  " + l
	}
	return result
}
