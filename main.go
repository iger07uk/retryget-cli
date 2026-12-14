package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const usageText = `usage: retryget <urls.txt> [--attempts N] [--base-delay D] [--max-delay D] [--timeout D]

Reads one absolute http(s) URL per line. Blank lines and lines starting with # are skipped.
`

var errHelp = errors.New("help requested")

type options struct {
	file      string
	attempts  int
	baseDelay time.Duration
	maxDelay  time.Duration
	timeout   time.Duration
}

func defaultOptions() options {
	return options{
		attempts:  4,
		baseDelay: 200 * time.Millisecond,
		maxDelay:  3 * time.Second,
		timeout:   10 * time.Second,
	}
}

func parseArgs(args []string) (options, error) {
	opts := defaultOptions()
	fs := flag.NewFlagSet("retryget", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.IntVar(&opts.attempts, "attempts", opts.attempts, "")
	fs.DurationVar(&opts.baseDelay, "base-delay", opts.baseDelay, "")
	fs.DurationVar(&opts.maxDelay, "max-delay", opts.maxDelay, "")
	fs.DurationVar(&opts.timeout, "timeout", opts.timeout, "")

	ordered, err := reorderArgs(args)
	if err != nil {
		return opts, err
	}
	if err := fs.Parse(ordered); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return opts, errHelp
		}
		return opts, err
	}
	if fs.NArg() != 1 {
		return opts, errors.New("missing URL file")
	}
	opts.file = fs.Arg(0)
	if opts.attempts < 1 || opts.attempts > 10 {
		return opts, errors.New("attempts must be an integer from 1 to 10")
	}
	if opts.baseDelay <= 0 || opts.maxDelay <= 0 || opts.timeout <= 0 {
		return opts, errors.New("durations must be positive")
	}
	if opts.maxDelay < opts.baseDelay {
		return opts, errors.New("max-delay must be greater than or equal to base-delay")
	}
	return opts, nil
}

func reorderArgs(args []string) ([]string, error) {
	flags := make([]string, 0, len(args))
	positional := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-h" || arg == "--help" {
			flags = append(flags, arg)
			continue
		}
		if strings.HasPrefix(arg, "-") {
			flags = append(flags, arg)
			if !strings.Contains(arg, "=") {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("%s requires a value", arg)
				}
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...), nil
}

func readURLs(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var urls []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls = append(urls, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return urls, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "retryget: %v\n\n%s", err, usageText)
		return 2
	}

	urls, err := readURLs(opts.file)
	if err != nil {
		fmt.Fprintf(stderr, "retryget: %v\n", err)
		return 2
	}
	if len(urls) == 0 {
		fmt.Fprintln(stderr, "retryget: URL file contains no URLs")
		return 2
	}

	client := &http.Client{Timeout: opts.timeout}
	policy := Policy{Attempts: opts.attempts, BaseDelay: opts.baseDelay, MaxDelay: opts.maxDelay}
	failed := false
	for _, rawURL := range urls {
		result := Fetch(context.Background(), client, rawURL, policy, sleepContext)
		if result.Err != nil {
			fmt.Fprintf(stdout, "FAIL %s attempts=%d error=%v\n", rawURL, result.Attempts, result.Err)
			failed = true
			continue
		}
		if result.Status < 200 || result.Status >= 300 {
			fmt.Fprintf(stdout, "FAIL %s status=%d attempts=%d\n", rawURL, result.Status, result.Attempts)
			failed = true
			continue
		}
		fmt.Fprintf(stdout, "OK %s status=%d attempts=%d\n", rawURL, result.Status, result.Attempts)
	}
	if failed {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
