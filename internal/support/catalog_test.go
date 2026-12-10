package support

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeProduct(t *testing.T) {
	lamp := `{"id":" lamp ","title":"Desk lamp","price":"RM 59.00","url":"https://shop.example.com/p/lamp",
		"options":[{"name":"Colour","values":["Black","White"]},{"name":"Size","values":["S","M"]}],
		"variants":[
			{"id":"lamp-bs","options":{"Colour":"Black","Size":"S"},"available":true},
			{"id":"lamp-ws","title":"White S","options":{"Colour":"White","Size":" S "},"price":"RM 49.00","image":"https://cdn.example.com/w.jpg"},
			{"id":"lamp-bs","options":{"Colour":"Black","Size":"S"},"available":false},
			{"id":"lamp-http","options":{"Colour":"Black","Size":"M"},"image":"http://cdn.example.com/a.jpg"},
			{"id":"lamp-bidi","title":"Lamp ‮gnp.exe","options":{"Colour":"Black","Size":"M"}},
			{"id":"lamp-red","options":{"Colour":"Red","Size":"M"}},
			{"id":"lamp-partial","options":{"Colour":"Black"}},
			{"id":"lamp-number","options":{"Colour":"Black","Size":"M"},"price":59},
			"not a variant"]}`
	product, ok := normalizeProduct(json.RawMessage(lamp))
	if !ok || product.ID != "lamp" || len(product.Options) != 2 || len(product.Variants) != 2 {
		t.Fatalf("lamp: %v %+v", ok, product)
	}
	if first, second := product.Variants[0], product.Variants[1]; first.ID != "lamp-bs" || !first.Available ||
		second.ID != "lamp-ws" || second.Available || second.Options["Size"] != "S" || second.Price != "RM 49.00" {
		t.Fatalf("variants: %+v", product.Variants)
	}

	many := make([]string, maxCatalogVariants+1)
	for i := range many {
		many[i] = fmt.Sprintf(`{"id":"v%d","options":{},"available":true}`, i)
	}
	refused := map[string]string{
		"no id":             `{"title":"Lamp"}`,
		"no title":          `{"id":"x"}`,
		"long title":        `{"id":"x","title":"` + strings.Repeat("a", 121) + `"}`,
		"bidi title":        `{"id":"x","title":"Lamp ⁦x"}`,
		"control character": `{"id":"x","title":"Lamp\nx"}`,
		"http image":        `{"id":"x","title":"Lamp","image":"http://cdn.example.com/a.jpg"}`,
		"credentials":       `{"id":"x","title":"Lamp","url":"https://user:pass@shop.example.com/"}`,
		"long price":        `{"id":"x","title":"Lamp","price":"` + strings.Repeat("9", 33) + `"}`,
		"four options":      `{"id":"x","title":"Lamp","options":[{"name":"a","values":["1"]},{"name":"b","values":["1"]},{"name":"c","values":["1"]},{"name":"d","values":["1"]}]}`,
		"duplicate option":  `{"id":"x","title":"Lamp","options":[{"name":"a","values":["1"]},{"name":"a","values":["2"]}]}`,
		"duplicate value":   `{"id":"x","title":"Lamp","options":[{"name":"a","values":["1","1"]}]}`,
		"no values":         `{"id":"x","title":"Lamp","options":[{"name":"a","values":[]}]}`,
		"long option name":  `{"id":"x","title":"Lamp","options":[{"name":"` + strings.Repeat("a", 33) + `","values":["1"]}]}`,
		"too many variants": `{"id":"x","title":"Lamp","variants":[` + strings.Join(many, ",") + `]}`,
		"no valid variant":  `{"id":"x","title":"Lamp","variants":[{"id":"","options":{}}]}`,
		"not an object":     `42`,
	}
	for name, body := range refused {
		if _, ok := normalizeProduct(json.RawMessage(body)); ok {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, ok := normalizeProduct(json.RawMessage(`{"id":"x","title":"Lamp","variants":[` + strings.Join(many[:maxCatalogVariants], ",") + `]}`)); !ok {
		t.Error("100 variants refused")
	}
	if !validCursor("abc-123_=") || validCursor("a b") || validCursor(strings.Repeat("a", maxCatalogCursor+1)) || validCursor("") {
		t.Error("cursor rules")
	}
}

func TestCatalogCard(t *testing.T) {
	product, _ := normalizeProduct(json.RawMessage(`{"id":"lamp","title":"Desk lamp","price":"RM 59.00",
		"image":"https://cdn.example.com/lamp.jpg","url":"https://shop.example.com/p/lamp",
		"options":[{"name":"Colour","values":["Black","White"]},{"name":"Size","values":["S"]}],
		"variants":[{"id":"lamp-ws","options":{"Size":"S","Colour":"White"},"image":"https://cdn.example.com/w.jpg"}]}`))
	if _, err := catalogCard(product, ""); !errors.Is(err, ErrVariantRequired) {
		t.Fatalf("no variant: %v", err)
	}
	if _, err := catalogCard(product, "nope"); !errors.Is(err, ErrUnknownVariant) {
		t.Fatalf("unknown variant: %v", err)
	}
	card, err := catalogCard(product, "lamp-ws")
	if err != nil || card.Source != "catalog" || card.VariantID != "lamp-ws" || card.Price != "RM 59.00" ||
		card.Image != "https://cdn.example.com/w.jpg" || card.URL != "https://shop.example.com/p/lamp" ||
		card.Available == nil || *card.Available || len(card.Fields) != 2 ||
		card.Fields[0] != (CardField{"Colour", "White"}) || card.Fields[1] != (CardField{"Size", "S"}) || !card.validate() {
		t.Fatalf("card: %v %+v", err, card)
	}
	plain, _ := normalizeProduct(json.RawMessage(`{"id":"mug","title":"Mug"}`))
	if card, err := catalogCard(plain, ""); err != nil || card.Available != nil || len(card.Fields) != 0 {
		t.Fatalf("plain card: %v %+v", err, card)
	}
	if _, err := catalogCard(plain, "mug-1"); !errors.Is(err, ErrUnknownVariant) {
		t.Fatalf("variant of a plain product: %v", err)
	}
}
