package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"sevenlink.im/pkg/guid"
)

// InboxNotification is one business notification in a person's in-app inbox,
// rendered for their locale.
type InboxNotification struct {
	ID        guid.ID           `json:"id"`
	Category  string            `json:"category"`
	Title     string            `json:"title,omitempty"`
	Body      string            `json:"body,omitempty"`
	LocKey    string            `json:"loc_key,omitempty"`
	LocArgs   []string          `json:"loc_args,omitempty"`
	Link      string            `json:"link,omitempty"`
	Image     string            `json:"image,omitempty"`
	Data      map[string]string `json:"data,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
	ReadAt    *time.Time        `json:"read_at,omitempty"`
}

// NotificationInbox is a page of the inbox, newest first, with the unread count.
type NotificationInbox struct {
	Items  []InboxNotification `json:"items"`
	Next   string              `json:"next,omitempty"`
	Unread int                 `json:"unread"`
}

// Inbox lists a person's inbox for one app.
func (s *Service) Inbox(ctx context.Context, tenant, actor guid.ID, app, locale, cursor string, limit int, unreadOnly bool) (NotificationInbox, error) {
	if app == "" {
		app = "default"
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if !appPattern.MatchString(app) {
		return NotificationInbox{}, ErrInvalid
	}
	conditions := []string{"tenant_id = ?", "actor_id = ?", "app_id = ?"}
	args := []any{tenant, actor, app}
	if cursor != "" {
		f := Filter{Cursor: cursor}
		at, id, ok, err := f.cursor()
		if err != nil || !ok {
			return NotificationInbox{}, ErrInvalid
		}
		conditions = append(conditions, "(created_at, notification_id) < (?, ?)")
		args = append(args, at, id)
	}
	if unreadOnly {
		conditions = append(conditions, "read_at IS NULL")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT notification_id, category_key, payload, created_at, read_at FROM notify_inbox
		WHERE `+strings.Join(conditions, " AND ")+` ORDER BY created_at DESC, notification_id DESC LIMIT ?`, append(args, limit+1)...)
	if err != nil {
		return NotificationInbox{}, err
	}
	defer rows.Close()
	page := NotificationInbox{Items: []InboxNotification{}}
	type raw struct {
		item InboxNotification
		body []byte
	}
	var found []raw
	for rows.Next() {
		var r raw
		var read sql.NullTime
		if err := rows.Scan(&r.item.ID, &r.item.Category, &r.body, &r.item.CreatedAt, &read); err != nil {
			return NotificationInbox{}, err
		}
		if read.Valid {
			r.item.ReadAt = &read.Time
		}
		found = append(found, r)
	}
	if err := rows.Err(); err != nil {
		return NotificationInbox{}, err
	}
	rows.Close()
	if len(found) > limit {
		found = found[:limit]
		last := found[limit-1].item
		page.Next = nextCursor(last.CreatedAt, int64(last.ID))
	}
	for _, r := range found {
		var p payload
		if err := json.Unmarshal(r.body, &p); err != nil {
			return NotificationInbox{}, err
		}
		item := r.item
		item.LocKey, item.LocArgs, item.Link, item.Image, item.Data = p.LocKey, p.LocArgs, p.Link, p.Image, p.Data
		if loc := p.Locale; locale == "" {
			locale = loc
		}
		text, ok, err := s.render(ctx, s.db, tenant, p, "inbox", locale)
		if err != nil {
			return NotificationInbox{}, err
		}
		if ok {
			item.Title, item.Body = text.Subject, text.Text
		}
		page.Items = append(page.Items, item)
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM notify_inbox WHERE tenant_id = ? AND actor_id = ? AND app_id = ?
		AND read_at IS NULL`, tenant, actor, app).Scan(&page.Unread)
	return page, err
}

// MarkRead marks inbox items read, or every item of the app with all.
func (s *Service) MarkRead(ctx context.Context, tenant, actor guid.ID, app string, ids []guid.ID, all bool) (int, error) {
	if app == "" {
		app = "default"
	}
	if !appPattern.MatchString(app) || len(ids) > 100 || (len(ids) == 0) == !all {
		return 0, ErrInvalid
	}
	query := `UPDATE notify_inbox SET read_at = UTC_TIMESTAMP(6), read_by = ? WHERE tenant_id = ? AND actor_id = ? AND app_id = ?
		AND read_at IS NULL`
	args := []any{actor, tenant, actor, app}
	if !all {
		query += " AND notification_id IN (?" + strings.Repeat(", ?", len(ids)-1) + ")"
		for _, id := range ids {
			args = append(args, id)
		}
	}
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	return int(n), err
}

// DeleteInbox removes one item from a person's inbox.
func (s *Service) DeleteInbox(ctx context.Context, tenant, actor, id guid.ID) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM notify_inbox WHERE tenant_id = ? AND actor_id = ? AND notification_id = ?`,
		tenant, actor, id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
