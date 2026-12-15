package httpserver

import (
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

const signedAssertion = "<signed-jwt>"

func describePlatformAssertion(operation *huma.Operation, guide integration) {
	operation.RequestBody.Content["application/json"].Example = map[string]string{"assertion": signedAssertion}
	operation.Description = "**Caller:** Your platform backend. Sign a JWT with your platform key and put it in the JSON body as `assertion`. " +
		"Include `aud` (`7link-im`), `iat`, `exp` (within five minutes of `iat`) and a fresh `jti` for each attempt. " +
		"See the [signing guide](/help/en-US/integration-principle).\n\n" + operation.Description
	var samples []string
	for _, sample := range guide.samples {
		if sample["lang"] == "Shell" {
			title := ""
			if sample["label"] != "curl" {
				title = "**" + sample["label"] + "**\n\n"
			}
			samples = append(samples, title+"```sh\n"+sample["source"]+"\n```")
		}
	}
	operation.Description += "\n\n### Signed claims and HTTP request\n\n" + strings.Join(samples, "\n\n")
}

func describeReferenceOperation(operation *huma.Operation) {
	switch operation.OperationID {
	case "listConversations":
		operation.Summary = "List up to 100 conversations (compatibility)"
		operation.Description = "Use `GET /v1/conversations/page` for conversation lists. This compatibility operation returns at most the first 100 conversations and has no continuation cursor."
	case "browseConversations":
		operation.Summary = "List and search conversations with pagination"
		operation.Description = "Use this operation for conversation lists. Start without `cursor`. For the next page pass `next_cursor` as `cursor` with the same filters. An omitted or empty `next_cursor` ends the list. `partial: true` means this search covered subjects only."
		operation.Responses["200"].Content["application/json"].Examples = map[string]*huma.Example{
			"empty": {Summary: "No matching conversations", Value: map[string]any{"items": []any{}}},
		}
	case "listMessages":
		operation.Summary = "Read conversation message history"
		operation.Description = "Use `after` to read newer messages or `before` to read older messages. Both bounds are exclusive and the returned messages are in ascending sequence order. If both are provided and `before` is positive, `before` takes precedence."
	case "listNotificationInbox", "listNotificationRecords", "listNotificationDeliveries", "listNotificationAudit":
		operation.Summary = map[string]string{
			"listNotificationInbox":      "List the signed-in person's inbox notifications",
			"listNotificationRecords":    "List notifications in the operations console",
			"listNotificationDeliveries": "List delivery attempts in the operations console",
			"listNotificationAudit":      "List notification audit entries in the operations console",
		}[operation.OperationID]
		operation.Description = "Start without `cursor`. Pass the returned `next` as `cursor` on the next request with the same filters. An omitted or empty `next` ends the list."
	case "getNotificationRecord":
		operation.Summary = "Inspect a notification in the operations console"
		operation.Description = "For the operations console with an administrator session token. Platform backends use `POST /v1/platform/notification-queries` with a signed assertion."
	case "getOperationsReport":
		operation.Summary = "Read the operations report as an administrator"
		operation.Description = "Requires a tenant administrator session token. Supply RFC 3339 timestamps with explicit offsets, for example `from=2026-12-01T00:00:00%2B08:00` and `to=2026-12-02T00:00:00%2B08:00`. The report uses the UTC interval `[from, to)` and accepts a range of up to 93 days."
	case "reportSMSProviderGet", "reportSMSProviderPost":
		operation.Description += " For a new integration, copy the callback URL from the SMS provider configuration in the operations console."
	case "sendPlatformNotification":
		media := operation.Responses["200"].Content["application/json"]
		media.Examples = map[string]*huma.Example{
			"queued":    notificationExample("Two deliveries queued for immediate processing", 2, false, false, nil),
			"scheduled": notificationExample("Scheduled for background processing", 0, true, false, nil),
			"duplicate": notificationExample("Existing send returned for the same client reference", 2, false, true, nil),
			"unresolvedRecipient": notificationExample("One recipient resolved and one could not be found", 1, false, false,
				[]map[string]string{{"sub": "account-80"}}),
		}
		operation.Responses["429"].Description = "The organization exceeded its sends_per_minute policy. Retry after the rate window with the same client_ref and a fresh assertion."
		operation.Responses["503"].Description = "The notification service or a requested channel provider is unavailable. Check the channel configuration before retrying."
		operation.Responses["429"].Content["application/problem+json"].Example = map[string]any{
			"title": "Too Many Requests", "status": 429, "detail": "too many notifications this minute",
		}
	case "putPlatformNotificationContacts":
		operation.Responses["200"].Content["application/json"].Example = map[string]any{"updated": 1, "unknown": []map[string]string{{"sub": "account-80"}}}
	case "changePlatformNotificationTopic":
		operation.Responses["200"].Content["application/json"].Example = map[string]any{"added": 1, "removed": 0, "unknown": []any{}}
	}
}

func notificationExample(summary string, queued int, scheduled, duplicate bool, unknown []map[string]string) *huma.Example {
	if unknown == nil {
		unknown = []map[string]string{}
	}
	return &huma.Example{Summary: summary, Value: map[string]any{
		"id": "8120001", "client_ref": "order-1029-shipped", "queued": queued, "skipped": 0,
		"scheduled": scheduled, "duplicate": duplicate, "unknown": unknown,
	}}
}
