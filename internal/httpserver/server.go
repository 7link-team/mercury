package httpserver

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"sevenlink.im/internal/support"
)

type ServerOptions struct {
	Monitor *Monitor
	Ready   func(context.Context) error
	// DisableDocs removes the landing page, /docs and /openapi.* (IM_API_DOCS=off).
	DisableDocs bool
	// Web contains the embedded pages. A nil filesystem disables Web serving.
	Web fs.FS
}

func Serve(ctx context.Context, listener net.Listener, chat *support.Service, websocket http.Handler, options ...ServerOptions) error {
	var ready atomic.Bool
	ready.Store(true)

	mux := http.NewServeMux()
	mux.Handle("/", handler(&ready, chat, options...))
	if websocket != nil {
		mux.Handle("GET /connection/websocket", websocket)
	}
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	stopped := make(chan error, 1)
	go func() {
		stopped <- server.Serve(listener)
	}()

	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		ready.Store(false)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return errors.Join(err, server.Close())
		}
		if err := <-stopped; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
