package support

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/pkg/guid"
)

// Card is a structured message. Today it is a product card. A requester
// sends the item they were viewing when they opened support; the client
// supplies every field, so agents treat it as unverified, like the item
// context. An agent's card from the product catalog is built by the server
// from the platform's data and marked with source "catalog". The server
// never fetches the link or the image.
type Card struct {
	Template string `json:"template" enum:"product"`
	ID       string `json:"id,omitempty" maxLength:"128" doc:"Your item ID"`
	// VariantID is the product variant (SKU); it needs ID.
	VariantID string      `json:"variant_id,omitempty" maxLength:"128" doc:"Your variant (SKU) ID"`
	Title     string      `json:"title" minLength:"1" maxLength:"120"`
	Price     string      `json:"price,omitempty" maxLength:"32" doc:"Display text such as RM 59.00"`
	Image     string      `json:"image,omitempty" maxLength:"2048" doc:"HTTPS image address"`
	URL       string      `json:"url,omitempty" maxLength:"2048" doc:"HTTPS address of the item page"`
	Fields    []CardField `json:"fields,omitempty" maxItems:"4"`
	// Available is set by the server on catalog cards with a variant; false shows it out of stock.
	Available *bool `json:"available,omitempty" readOnly:"true" doc:"Set by the server on catalog cards with a variant; false means out of stock. Ignored in requests."`
	// Source is "catalog" when the server built the card from the platform catalog.
	Source string `json:"source,omitempty" enum:"catalog" readOnly:"true" doc:"catalog when the server built the card from the platform catalog (verified); absent when a client supplied it (unverified). Ignored in requests."`
}

// CardField is one short labelled detail, such as a colour or size.
type CardField struct {
	Label string `json:"label" minLength:"1" maxLength:"32"`
	Value string `json:"value" minLength:"1" maxLength:"120"`
}

const maxCardFields = 4

// httpsURL accepts an absolute HTTPS address without credentials.
func httpsURL(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 2048 || strings.ContainsFunc(value, unsafeRune) || strings.ContainsAny(value, " \"'<>\\") {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil
}

func optionalLine(value string, max int) bool { return value == "" || singleLine(value, max) }

func (c *Card) validate() bool {
	if c == nil || c.Template != "product" || !singleLine(c.Title, 120) || !optionalLine(c.ID, 128) ||
		!optionalLine(c.VariantID, 128) || (c.VariantID != "" && c.ID == "") ||
		!optionalLine(c.Price, 32) || !httpsURL(c.Image) || !httpsURL(c.URL) || len(c.Fields) > maxCardFields {
		return false
	}
	for _, field := range c.Fields {
		if !singleLine(field.Label, 32) || !singleLine(field.Value, 120) {
			return false
		}
	}
	return true
}

// text is the card's plain-text form, stored as the message body so search,
// previews, notifications and email replies read it like any message.
func (c *Card) text() string {
	lines := []string{c.Title}
	if c.Price != "" {
		lines = append(lines, c.Price)
	}
	for _, field := range c.Fields {
		lines = append(lines, field.Label+": "+field.Value)
	}
	if c.URL != "" {
		lines = append(lines, c.URL)
	}
	return strings.Join(lines, "\n")
}

func sameCard(stored, requested *Card) bool {
	if stored == nil || requested == nil {
		return stored == requested
	}
	return stored.Template == requested.Template && stored.ID == requested.ID && stored.VariantID == requested.VariantID &&
		stored.Title == requested.Title && stored.Price == requested.Price && stored.Image == requested.Image &&
		stored.URL == requested.URL && slices.Equal(stored.Fields, requested.Fields) && stored.Source == requested.Source &&
		(stored.Available == nil) == (requested.Available == nil) && (stored.Available == nil || *stored.Available == *requested.Available)
}

// sendCard sends a card the client supplied. Its variant, when the catalog
// is configured, must be one the catalog lists for the product; the card
// itself stays unverified.
func (s *Service) sendCard(ctx context.Context, caller actor, id guid.ID, key string, card Card) (Message, error) {
	card.Source, card.Available = "", nil // set only by the server for catalog cards
	if !card.validate() || !keyPattern.MatchString(key) {
		return Message{}, ErrInvalid
	}
	if card.VariantID != "" && s.catalog != nil {
		if err := s.checkVariant(ctx, caller, id, card.ID, card.VariantID); err != nil {
			return Message{}, err
		}
	}
	return s.postCard(ctx, caller, id, key, card)
}

// postCard stores a validated card as a message.
func (s *Service) postCard(ctx context.Context, caller actor, id guid.ID, key string, card Card) (Message, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer tx.Rollback()
	message, err := s.appendMessage(ctx, tx, caller, id, key, card.text(), nil, &card)
	if err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, err
	}
	s.counted(caller.tenantID, message)
	return message, nil
}

func (s *Service) registerCards(api huma.API) {
	secured(api, "POST", "/v1/conversations/{id}/cards", "sendCard", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Body struct {
			RequestKey string `json:"request_key" maxLength:"36"`
			Card       Card   `json:"card"`
		}
	}) (Message, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Message{}, err
		}
		return s.sendCard(ctx, a, id, in.Body.RequestKey, in.Body.Card)
	})
}
