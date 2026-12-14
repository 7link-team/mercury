package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"sevenlink.im/internal/support"
	humax "sevenlink.im/pkg/extension/huma"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
)

type probeOutput struct {
	Status       int
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		State string `json:"status"`
	}
}

func handler(ready *atomic.Bool, chat *support.Service, options ...ServerOptions) http.Handler {
	mux, _ := build(ready, chat, options...)
	return mux
}

// build returns the router and its API, whose OpenAPI document describes it.
func build(ready *atomic.Bool, chat *support.Service, options ...ServerOptions) (http.Handler, huma.API) {
	var settings ServerOptions
	if len(options) != 0 {
		settings = options[0]
	}
	mux := chi.NewRouter()
	if settings.Monitor != nil {
		mux.Use(settings.Monitor.Middleware)
	}
	api := humax.New(mux, apiConfig(settings))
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
	describeOpenAPI(api.OpenAPI())
	if settings.Web != nil {
		return serveWeb(mux, settings.Web), api
	}
	return mux, api
}

// PublishedOpenAPI returns the API document of a deployment without optional
// integrations (inbound mail appears only when mailboxes are configured), as
// JSON or YAML. It does not touch any datastore.
func PublishedOpenAPI(format string) ([]byte, error) {
	var ready atomic.Bool
	_, api := build(&ready, support.New(nil))
	document := api.OpenAPI()
	if len(document.Paths) == 0 {
		return nil, errors.New("the OpenAPI document has no paths")
	}
	switch format {
	case "json":
		body, err := json.MarshalIndent(document, "", "  ")
		return append(body, '\n'), err
	case "yaml":
		return document.YAML()
	}
	return nil, fmt.Errorf("unknown OpenAPI format %q", format)
}

// apiConfig serves the landing page, the documentation site and the OpenAPI
// document unless they are disabled, and keeps the plain response contract.
func apiConfig(settings ServerOptions) humax.Config {
	config := humax.DefaultConfig("7link-IM", openAPIVersion)
	config.PlainResponses = true
	enabled := !settings.DisableDocs
	config.Landing = humax.LandingConfig{Enabled: enabled, Resources: []humax.LandingResource{
		{ID: "help", Title: "Help center", Description: "Workflows, administration and the Spring Boot integration guide", Href: "/help"},
		{ID: "liveness", Title: "Liveness", Description: "Process liveness probe", Href: "/livez"},
		{ID: "readiness", Title: "Readiness", Description: "Readiness of the replica and its datastore", Href: "/readyz"},
	}}
	config.Docs = humax.EndpointConfig{Enabled: enabled, Advertise: enabled}
	config.OpenAPI = humax.EndpointConfig{Enabled: enabled, Advertise: enabled}
	return config
}

func probe(code int, state string) *probeOutput {
	output := &probeOutput{Status: code, CacheControl: "no-store"}
	output.Body.State = state
	return output
}
