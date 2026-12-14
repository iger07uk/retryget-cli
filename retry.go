package main

import (
	"context"
	"io"
	"net/http"
	"time"
)

type Policy struct {
	Attempts  int
	BaseDelay time.Duration
	MaxDelay  time.Duration
}

type Result struct {
	URL      string
	Status   int
	Attempts int
	Err      error
}

type WaitFunc func(context.Context, time.Duration) error

func (p Policy) Delay(failedAttempt int) time.Duration {
	if p.BaseDelay <= 0 {
		return 0
	}
	maxDelay := p.MaxDelay
	if maxDelay <= 0 || maxDelay < p.BaseDelay {
		maxDelay = p.BaseDelay
	}
	delay := p.BaseDelay
	for attempt := 1; attempt < failedAttempt; attempt++ {
		if delay >= maxDelay/2 {
			return maxDelay
		}
		delay *= 2
	}
	if delay > maxDelay {
		return maxDelay
	}
	return delay
}

func retryableStatus(status int) bool {
	return status == http.StatusTooManyRequests || (status >= 500 && status <= 599)
}

func Fetch(ctx context.Context, client *http.Client, rawURL string, policy Policy, wait WaitFunc) Result {
	result := Result{URL: rawURL}
	if policy.Attempts < 1 {
		policy.Attempts = 1
	}
	if client == nil {
		client = http.DefaultClient
	}
	if wait == nil {
		wait = sleepContext
	}

	for attempt := 1; attempt <= policy.Attempts; attempt++ {
		result.Attempts = attempt
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			result.Err = err
			return result
		}
		response, err := client.Do(request)
		if err != nil {
			result.Err = err
			if attempt == policy.Attempts || ctx.Err() != nil {
				return result
			}
			if err := wait(ctx, policy.Delay(attempt)); err != nil {
				result.Err = err
				return result
			}
			continue
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		result.Status = response.StatusCode
		result.Err = nil
		if !retryableStatus(response.StatusCode) || attempt == policy.Attempts {
			return result
		}
		if err := wait(ctx, policy.Delay(attempt)); err != nil {
			result.Err = err
			return result
		}
	}
	return result
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
