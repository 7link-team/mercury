package support

import "testing"

func TestCardValidation(t *testing.T) {
	valid := Card{Template: "product", ID: "sku-1", Title: "Desk lamp", Price: "RM 59.00",
		Image: "https://cdn.example.com/a.jpg", URL: "https://shop.example.com/p/1",
		Fields: []CardField{{Label: "Colour", Value: "Black"}}}
	if !valid.validate() {
		t.Fatal("a complete product card was refused")
	}
	if minimal := (Card{Template: "product", Title: "Lamp"}); !minimal.validate() {
		t.Fatal("a card with only a title was refused")
	}
	bad := map[string]func(*Card){
		"no title":          func(c *Card) { c.Title = " " },
		"long title":        func(c *Card) { c.Title = string(make([]rune, 121)) },
		"unknown template":  func(c *Card) { c.Template = "order" },
		"http image":        func(c *Card) { c.Image = "http://cdn.example.com/a.jpg" },
		"script link":       func(c *Card) { c.URL = "javascript:alert(1)" },
		"credentials":       func(c *Card) { c.URL = "https://user:pass@shop.example.com/" },
		"relative link":     func(c *Card) { c.URL = "/p/1" },
		"control character": func(c *Card) { c.Price = "RM\n59" },
		"too many fields": func(c *Card) {
			c.Fields = []CardField{{"a", "1"}, {"b", "2"}, {"c", "3"}, {"d", "4"}, {"e", "5"}}
		},
		"empty field value":  func(c *Card) { c.Fields = []CardField{{Label: "Colour"}} },
		"variant without ID": func(c *Card) { c.ID, c.VariantID = "", "sku-1-black" },
		"long variant":       func(c *Card) { c.VariantID = string(make([]rune, 129)) },
	}
	for name, change := range bad {
		card := valid
		card.Fields = append([]CardField(nil), valid.Fields...)
		change(&card)
		if card.validate() {
			t.Errorf("%s: accepted", name)
		}
	}
	if got := valid.text(); got != "Desk lamp\nRM 59.00\nColour: Black\nhttps://shop.example.com/p/1" {
		t.Fatalf("text form: %q", got)
	}
	changed := valid
	changed.Fields = []CardField{{Label: "Colour", Value: "White"}}
	if !sameCard(&valid, &valid) || sameCard(&valid, &changed) || sameCard(&valid, nil) || !sameCard(nil, nil) {
		t.Fatal("sameCard")
	}
	inStock, soldOut := true, false
	variant := valid
	variant.VariantID, variant.Available, variant.Source = "sku-1-black", &inStock, "catalog"
	if !variant.validate() {
		t.Fatal("a card with a variant was refused")
	}
	other := variant
	other.Available = &soldOut
	unverified := variant
	unverified.Source = ""
	if !sameCard(&variant, &variant) || sameCard(&variant, &other) || sameCard(&variant, &unverified) || sameCard(&valid, &variant) {
		t.Fatal("sameCard with variants")
	}
}
