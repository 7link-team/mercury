package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

func TestRun(t *testing.T) {
	t.Setenv("IM_MYSQL_DSN", "")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx, "127.0.0.1:0", logger); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, "127.0.0.1:bad-port", logger); err == nil {
		t.Fatal("expected invalid address error")
	}
}
