package support

import (
	"context"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
)

func registerAttachments(api huma.API, s *Service) {
	const path = "/v1/conversations/{id}/attachments"
	security := []map[string][]string{{"bearer": {}}}
	slots := make(chan struct{}, 8)
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: path, OperationID: "sendAttachment",
		Security: security, MaxBodyBytes: MaxAttachmentBytes + 1,
		Errors: []int{400, 401, 404, 409, 413, 415, 429, 500, 503},
		Middlewares: huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
			if s.attachments == nil {
				_ = huma.WriteErr(api, ctx, http.StatusServiceUnavailable, ErrAttachmentsUnavailable.Error())
				return
			}
			if ctx.Header("Content-Type") != "application/octet-stream" {
				_ = huma.WriteErr(api, ctx, http.StatusUnsupportedMediaType, "expected application/octet-stream")
				return
			}
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
				next(ctx)
			default:
				ctx.SetHeader("Retry-After", "1")
				_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "upload capacity reached")
			}
		}},
	}, func(ctx context.Context, in *struct {
		ConversationPath
		Key     string `header:"Idempotency-Key" required:"true" maxLength:"36"`
		Name    string `query:"name" required:"true" maxLength:"180"`
		Kind    string `query:"kind" enum:"file,voice" default:"file"`
		RawBody []byte
	}) (*response[Message], error) {
		caller := ctx.Value(callerKey{}).(actor)
		if len(in.RawBody) > MaxAttachmentBytes {
			return nil, huma.Error413RequestEntityTooLarge("attachment exceeds 10 MiB")
		}
		meta, err := attachmentDetails(in.Name, in.Kind, in.RawBody)
		if err != nil {
			return nil, httpError(err)
		}
		id, err := s.resolveConversationID(ctx, caller.tenantID, in.ID)
		if err != nil {
			return nil, httpError(err)
		}
		return respond(s.uploadAttachment(ctx, caller, id, in.Key, meta, in.RawBody))
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: path + "/{sequence}", OperationID: "downloadAttachment",
		Security: security, Errors: []int{400, 401, 404, 429, 500, 503},
		Responses: map[string]*huma.Response{"200": {
			Description: "Attachment bytes",
			Content: map[string]*huma.MediaType{
				"application/octet-stream": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				"audio/webm":               {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				"audio/ogg":                {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				"audio/mp4":                {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				"audio/mpeg":               {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				"audio/wav":                {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				"audio/aac":                {Schema: &huma.Schema{Type: "string", Format: "binary"}},
			},
		}},
	}, func(ctx context.Context, in *struct {
		ConversationPath
		Sequence int64 `path:"sequence" minimum:"1"`
	}) (*huma.StreamResponse, error) {
		caller := ctx.Value(callerKey{}).(actor)
		id, err := s.resolveConversationID(ctx, caller.tenantID, in.ID)
		if err != nil {
			return nil, httpError(err)
		}
		meta, body, err := s.attachment(ctx, caller, id, in.Sequence)
		if err != nil {
			return nil, httpError(err)
		}
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			defer body.Close()
			disposition := "attachment"
			if meta.Kind == "voice" {
				disposition = "inline"
			}
			ctx.SetHeader("Content-Type", meta.MediaType)
			ctx.SetHeader("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": meta.Name}))
			ctx.SetHeader("Content-Length", strconv.Itoa(meta.Size))
			ctx.SetHeader("X-Content-Type-Options", "nosniff")
			// A file opened straight from this URL gets no script and no origin.
			ctx.SetHeader("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
			ctx.SetStatus(http.StatusOK)
			if _, err := io.CopyN(ctx.BodyWriter(), body, int64(meta.Size)); err != nil {
				slog.Warn("stream conversation attachment", "error", err)
			}
		}}, nil
	})
}
