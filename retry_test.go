package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func noWait(context.Context, time.Duration) error { return nil }

func TestPolicyDelayCapped(t *testing.T) {
	policy := Policy{Attempts: 4, BaseDelay: 100 * time.Millisecond, MaxDelay: 350 * time.Millisecond}
	cases := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 100 * time.Millisecond},
		{2, 200 * time.Millisecond},
		{3, 350 * time.Millisecond},
		{4, 350 * time.Millisecond},
	}
	for _, tc := range cases {
		if got := policy.Delay(tc.attempt); got != tc.want {
			t.Fatalf("Delay(%d) = %s, want %s", tc.attempt, got, tc.want)
		}
	}
}

func TestFetchRetriesServerErrors(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&hits, 1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	policy := Policy{Attempts: 3, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	result := Fetch(context.Background(), server.Client(), server.URL, policy, noWait)
	if result.Err != nil {
		t.Fatalf("Fetch returned error: %v", result.Err)
	}
	if result.Status != http.StatusOK || result.Attempts != 3 {
		t.Fatalf("status=%d attempts=%d, want status=200 attempts=3", result.Status, result.Attempts)
	}
	if hits != 3 {
		t.Fatalf("server hits=%d, want 3", hits)
	}
}

func TestFetchStopsOnNonRetryableStatus(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	policy := Policy{Attempts: 4, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	result := Fetch(context.Background(), server.Client(), server.URL, policy, noWait)
	if result.Err != nil {
		t.Fatalf("Fetch returned error: %v", result.Err)
	}
	if result.Status != http.StatusNotFound || result.Attempts != 1 {
		t.Fatalf("status=%d attempts=%d, want status=404 attempts=1", result.Status, result.Attempts)
	}
	if hits != 1 {
		t.Fatalf("server hits=%d, want 1", hits)
	}
}

func TestFetchHonorsAttemptLimit(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	policy := Policy{Attempts: 2, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond}
	result := Fetch(context.Background(), server.Client(), server.URL, policy, noWait)
	if result.Err != nil {
		t.Fatalf("Fetch returned error: %v", result.Err)
	}
	if result.Status != http.StatusBadGateway || result.Attempts != 2 {
		t.Fatalf("status=%d attempts=%d, want status=502 attempts=2", result.Status, result.Attempts)
	}
	if hits != 2 {
		t.Fatalf("server hits=%d, want 2", hits)
	}
}

func TestReadURLsSkipsCommentsAndBlanks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "urls.txt")
	content := "# comment\n\nhttps://alpha.test/one\n  https://beta.test/two  \n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	urls, err := readURLs(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(urls) != 2 {
		t.Fatalf("len(urls)=%d, want 2", len(urls))
	}
	if urls[0] != "https://alpha.test/one" || urls[1] != "https://beta.test/two" {
		t.Fatalf("unexpected urls: %v", urls)
	}
}

func TestParseArgsAllowsFlagsAfterFile(t *testing.T) {
	opts, err := parseArgs([]string{"urls.txt", "--attempts", "4", "--base-delay", "10ms", "--max-delay", "40ms", "--timeout", "2s"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.file != "urls.txt" || opts.attempts != 4 || opts.timeout != 2*time.Second {
		t.Fatalf("unexpected options: %+v", opts)
	}
}
