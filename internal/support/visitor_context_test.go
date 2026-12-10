package support

import (
	"errors"
	"strings"
	"testing"
)

func TestClientContextValidation(t *testing.T) {
	valid := ClientContext{Channel: "web", PageURL: "https://shop.example/p/1?utm=ad", PageTitle: "Rain Jacket",
		Referrer: "http://search.example/q", Item: &ContextItem{Type: "product", ID: "77", Title: "Jacket",
			URL: "https://shop.example/p/1", Price: "RM 10", VariantID: "77-red-l", Variant: "颜色: 红 / 尺码: L"}}
	if err := valid.validate(); err != nil {
		t.Fatalf("valid context refused: %v", err)
	}
	// Agents see these values, so they are filtered like card and subject text.
	for name, change := range map[string]func(*ClientContext){
		"bidi in page title":     func(c *ClientContext) { c.PageTitle = "Order ‮gnp.exe" },
		"isolate in page title":  func(c *ClientContext) { c.PageTitle = "a⁦b" },
		"bidi in item title":     func(c *ClientContext) { c.Item.Title = "Refund ‮00.1$" },
		"mark in item id":        func(c *ClientContext) { c.Item.ID = "77‏" },
		"bidi in item price":     func(c *ClientContext) { c.Item.Price = "‭10" },
		"bidi in variant":        func(c *ClientContext) { c.Item.Variant = "Red ‮L" },
		"line break in variant":  func(c *ClientContext) { c.Item.Variant = "Red\nL" },
		"variant too long":       func(c *ClientContext) { c.Item.Variant = strings.Repeat("v", 121) },
		"mark in variant id":     func(c *ClientContext) { c.Item.VariantID = "77-red‏" },
		"variant id too long":    func(c *ClientContext) { c.Item.VariantID = strings.Repeat("v", 129) },
		"bidi in app name":       func(c *ClientContext) { c.AppName = "App؜" },
		"credentials in page":    func(c *ClientContext) { c.PageURL = "https://user:secret@shop.example/p" },
		"user in referrer":       func(c *ClientContext) { c.Referrer = "https://user@search.example/" },
		"credentials in item":    func(c *ClientContext) { c.Item.URL = "http://user:pw@shop.example/x" },
		"fragment in page":       func(c *ClientContext) { c.PageURL = "https://shop.example/p#access_token=abc" },
		"empty fragment in item": func(c *ClientContext) { c.Item.URL = "https://shop.example/p#" },
		"fragment in referrer":   func(c *ClientContext) { c.Referrer = "https://search.example/#q" },
		"bidi in page URL":       func(c *ClientContext) { c.PageURL = "https://shop.example/‮p" },
	} {
		candidate := valid
		item := *valid.Item
		candidate.Item = &item
		change(&candidate)
		if err := candidate.validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if validAttributes(map[string]string{"Level": "Gold‮"}) {
		t.Error("attribute with a text-direction character accepted")
	}
}
