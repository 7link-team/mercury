package support

import (
	"context"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/pkg/guid"
)

type Article struct {
	ID        guid.ID `json:"id"`
	Title     string  `json:"title"`
	Body      string  `json:"body,omitempty"`
	Revision  int64   `json:"revision"`
	Published bool    `json:"published"`
}

type ArticleContent struct {
	Title string `json:"title" maxLength:"160"`
	Body  string `json:"body" maxLength:"4000"`
}

type ArticlePath struct {
	ID string `path:"id" maxLength:"36"`
}

func registerKnowledge(api huma.API, s *Service) {
	const path = "/v1/knowledge/articles"
	secured(api, "GET", path, "listKnowledge", func(ctx context.Context, a actor, in *struct {
		Query  string `query:"q" maxLength:"100"`
		After  string `query:"after" maxLength:"36"`
		Drafts bool   `query:"drafts"`
	}) ([]Article, error) {
		return s.knowledgeArticles(ctx, a, in.Query, in.After, in.Drafts)
	})
	secured(api, "GET", path+"/{id}", "getKnowledge", func(ctx context.Context, a actor, in *struct {
		ArticlePath
		Draft bool `query:"draft"`
	}) (Article, error) {
		return s.knowledgeArticle(ctx, a, in.ID, in.Draft)
	})
	secured(api, "POST", path, "createKnowledgeDraft", func(ctx context.Context, a actor, in *struct {
		Body ArticleContent
	}) (Article, error) {
		if !a.admin {
			return Article{}, ErrForbidden
		}
		content, err := validateArticle(in.Body)
		if err != nil {
			return Article{}, err
		}
		id, err := s.nextBusinessID()
		if err != nil {
			return Article{}, err
		}
		article := Article{ID: id, Title: content.Title, Body: content.Body, Revision: 1}
		_, err = s.db.ExecContext(ctx, `INSERT INTO knowledge_articles (tenant_id, id, draft_title, draft_body)
            VALUES (?, ?, ?, ?)`, a.tenantID, article.ID, article.Title, article.Body)
		return article, err
	})
	secured(api, "PUT", path+"/{id}", "editKnowledgeDraft", func(ctx context.Context, a actor, in *struct {
		ArticlePath
		Body struct {
			ArticleContent
			Revision int64 `json:"revision" minimum:"1"`
		}
	}) (Article, error) {
		if !a.admin {
			return Article{}, ErrForbidden
		}
		content, err := validateArticle(in.Body.ArticleContent)
		if err != nil {
			return Article{}, err
		}
		id, err := s.resolveArticleID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Article{}, err
		}
		return s.changeArticle(ctx, a, id, in.Body.Revision,
			"draft_title = ?, draft_body = ?", content.Title, content.Body)
	})
	secured(api, "PUT", path+"/{id}/publication", "setKnowledgePublication", func(ctx context.Context, a actor, in *struct {
		ArticlePath
		Body struct {
			Revision  int64 `json:"revision" minimum:"1"`
			Published bool  `json:"published"`
		}
	}) (Article, error) {
		if !a.admin {
			return Article{}, ErrForbidden
		}
		fields := "live_title = NULL, live_body = NULL"
		if in.Body.Published {
			fields = "live_title = draft_title, live_body = draft_body"
		}
		id, err := s.resolveArticleID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Article{}, err
		}
		return s.changeArticle(ctx, a, id, in.Body.Revision, fields)
	})
}

func validateArticle(content ArticleContent) (ArticleContent, error) {
	content.Title = strings.TrimSpace(content.Title)
	content.Body = strings.TrimSpace(content.Body)
	if !validText(content.Title, 160) || !validText(content.Body, 4000) {
		return ArticleContent{}, ErrInvalid
	}
	return content, nil
}

func articleFields(a actor, draft bool) (title, body, visible string, err error) {
	if a.role != "agent" || (draft && !a.admin) {
		return "", "", "", ErrForbidden
	}
	if draft {
		return "draft_title", "draft_body", "", nil
	}
	return "live_title", "live_body", " AND live_title IS NOT NULL", nil
}

// resolveArticleID translates older URL keys at the API boundary.
func (s *Service) resolveArticleID(ctx context.Context, tenantID guid.ID, key string) (guid.ID, error) {
	number, err := strconv.ParseInt(key, 10, 64)
	if err == nil && number > 0 && strconv.FormatInt(number, 10) == key {
		return guid.ID(number), nil
	}
	if !keyPattern.MatchString(key) {
		return 0, ErrNotFound
	}
	var id guid.ID
	err = s.db.QueryRowContext(ctx, `SELECT id FROM knowledge_articles WHERE tenant_id = ? AND legacy_key = ?`,
		tenantID, key).Scan(&id)
	return id, lookupError(err)
}

func (s *Service) knowledgeArticle(ctx context.Context, a actor, key string, draft bool) (Article, error) {
	title, body, visible, err := articleFields(a, draft)
	if err != nil {
		return Article{}, err
	}
	id, err := s.resolveArticleID(ctx, a.tenantID, key)
	if err != nil {
		return Article{}, err
	}
	var article Article
	err = s.db.QueryRowContext(ctx, "SELECT id, "+title+", "+body+", revision, live_title IS NOT NULL"+
		" FROM knowledge_articles WHERE tenant_id = ? AND id = ?"+visible, a.tenantID, id).
		Scan(&article.ID, &article.Title, &article.Body, &article.Revision, &article.Published)
	return article, lookupError(err)
}

func (s *Service) knowledgeArticles(ctx context.Context, a actor, query, after string, drafts bool) ([]Article, error) {
	title, body, visible, err := articleFields(a, drafts)
	if err != nil {
		return nil, err
	}
	var cursor guid.ID
	if after != "" {
		cursor, err = s.resolveArticleID(ctx, a.tenantID, after)
		if err != nil {
			return nil, err
		}
	}
	query = strings.TrimSpace(query)
	rows, err := s.db.QueryContext(ctx, "SELECT id, "+title+", revision, live_title IS NOT NULL"+
		" FROM knowledge_articles WHERE tenant_id = ? AND id > ?"+visible+
		" AND (LOCATE(?, "+title+") > 0 OR LOCATE(?, "+body+") > 0) ORDER BY id LIMIT 50",
		a.tenantID, cursor, query, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	articles := make([]Article, 0)
	for rows.Next() {
		var article Article
		if err := rows.Scan(&article.ID, &article.Title, &article.Revision, &article.Published); err != nil {
			return nil, err
		}
		articles = append(articles, article)
	}
	return articles, rows.Err()
}

func (s *Service) changeArticle(ctx context.Context, a actor, id guid.ID, revision int64, fields string, fieldsArgs ...any) (Article, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Article{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, a.tenantID, a.id); err != nil {
		return Article{}, err
	}
	var current int64
	err = tx.QueryRowContext(ctx, "SELECT revision FROM knowledge_articles WHERE tenant_id = ? AND id = ? FOR UPDATE",
		a.tenantID, id).Scan(&current)
	if err != nil {
		return Article{}, lookupError(err)
	}
	if revision != current {
		return Article{}, ErrConflict
	}
	_, err = tx.ExecContext(ctx, "UPDATE knowledge_articles SET "+fields+
		", revision = revision + 1 WHERE tenant_id = ? AND id = ?", append(fieldsArgs, a.tenantID, id)...)
	if err != nil {
		return Article{}, err
	}
	var article Article
	err = tx.QueryRowContext(ctx, `SELECT id, draft_title, draft_body, revision, live_title IS NOT NULL
        FROM knowledge_articles WHERE tenant_id = ? AND id = ?`, a.tenantID, id).
		Scan(&article.ID, &article.Title, &article.Body, &article.Revision, &article.Published)
	if err != nil {
		return Article{}, err
	}
	return article, tx.Commit()
}
