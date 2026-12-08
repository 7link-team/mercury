package httpserver

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	"sevenlink.im/internal/support"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

type probeOutput struct {
	Status       int
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		State string `json:"status"`
	}
}

func handler(ready *atomic.Bool, chat *support.Service, options ...ServerOptions) http.Handler {
	var settings ServerOptions
	if len(options) != 0 {
		settings = options[0]
	}
	mux := http.NewServeMux()
	config := huma.DefaultConfig("7link-IM API", "0.1.0")
	config.CreateHooks = nil
	config.DocsPath = ""
	api := humago.New(mux, config)
	if settings.Monitor != nil {
		api.UseMiddleware(settings.Monitor.observe)
	}

	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: "/livez", OperationID: "getLiveness",
	}, func(context.Context, *struct{}) (*probeOutput, error) {
		return probe(http.StatusOK, "alive"), nil
	})

	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: "/readyz", OperationID: "getReadiness",
		Responses: map[string]*huma.Response{
			"503": {Description: "The server is draining or its primary datastore is unavailable", Content: map[string]*huma.MediaType{
				"application/json": {Schema: &huma.Schema{
					Type:       "object",
					Properties: map[string]*huma.Schema{"status": {Type: "string"}},
					Required:   []string{"status"},
				}},
			}},
		},
	}, func(ctx context.Context, _ *struct{}) (*probeOutput, error) {
		if !ready.Load() {
			return probe(http.StatusServiceUnavailable, "draining"), nil
		}
		if settings.Ready != nil {
			probeCtx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			if settings.Ready(probeCtx) != nil {
				return probe(http.StatusServiceUnavailable, "dependency_unavailable"), nil
			}
		}
		return probe(http.StatusOK, "ready"), nil
	})
	if chat != nil {
		support.Register(api, chat)
	}
	return mux
}

func probe(code int, state string) *probeOutput {
	output := &probeOutput{Status: code, CacheControl: "no-store"}
	output.Body.State = state
	return output
}
