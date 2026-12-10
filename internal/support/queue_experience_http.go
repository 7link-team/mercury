package support

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/pkg/guid"
)

// QueuePolicyPath names a queue policy: "default" or a queue ID.
type QueuePolicyPath struct {
	Queue string `path:"queue" maxLength:"20"`
}

func registerQueueExperience(api huma.API, s *Service) {
	secured(api, "GET", "/v1/conversations/{id}/queue", "getQueueStatus", func(ctx context.Context, a actor, in *struct {
		ConversationPath
	}) (QueueStatus, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return QueueStatus{}, err
		}
		return s.queueStatus(ctx, a, id)
	})
	secured(api, "POST", "/v1/conversations/{id}/leave-message", "leaveMessage", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Body Contact
	}) (QueueStatus, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return QueueStatus{}, err
		}
		return s.leaveMessage(ctx, a, id, in.Body)
	})
	secured(api, "GET", "/v1/conversations/{id}/articles/{article}", "getSuggestedArticle", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Article string `path:"article" maxLength:"20"`
	}) (SuggestedArticle, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return SuggestedArticle{}, err
		}
		article, err := guid.Parse(in.Article)
		if err != nil {
			return SuggestedArticle{}, ErrNotFound
		}
		return s.suggestedArticle(ctx, a, id, article)
	})
	secured(api, "GET", "/v1/console/queue-policies", "listQueuePolicies", func(ctx context.Context, a actor, in *QueueOverridesQuery) (QueueOverridesPage, error) {
		return s.queueOverrides(ctx, a, *in)
	})
	secured(api, "GET", "/v1/console/queue-policies/{queue}", "getQueuePolicy", func(ctx context.Context, a actor, in *QueuePolicyPath) (QueuePolicy, error) {
		return s.queuePolicy(ctx, a, in.Queue)
	})
	secured(api, "PUT", "/v1/console/queue-policies/{queue}", "putQueuePolicy", func(ctx context.Context, a actor, in *struct {
		QueuePolicyPath
		Body QueuePolicyChange
	}) (completedAction, error) {
		err := s.putQueuePolicy(ctx, a, in.Queue, in.Body)
		return completedAction{Completed: err == nil}, err
	})
}
