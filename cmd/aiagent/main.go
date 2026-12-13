package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"paepcke.de/aiagent"
	"paepcke.de/aiagent/internal/version"
)

func main() {
	fmt.Fprintln(os.Stderr, "[aiagent]", version.Version)
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprintln(os.Stderr, "[aiagent] pipe an email into stdin, for example: cat example-email1.txt | aiagent")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := run(ctx, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "[aiagent]", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, in io.Reader, out io.Writer) error {
	raw, err := io.ReadAll(in)
	if err != nil {
		return fmt.Errorf("reading stdin: %w", err)
	}
	models := aiagent.FromEnv()
	m := aiagent.EMail{Raw: string(raw)}
	m.Local.TargetLangConfidence = 0.84
	m.ProcessLocal()
	var errs []error
	if m.Ready() {
		if err := m.Decide(ctx, models.Decision); err != nil {
			errs = append(errs, err)
		}
		if m.Decision.Cancel {
			if err := m.DraftReply(ctx, models.Reply); err != nil {
				errs = append(errs, err)
			}
		}
	}
	fmt.Fprint(out, m.Report())
	return errors.Join(errs...)
}
