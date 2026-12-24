package store

import "testing"

func TestVendorFromURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.amazon.de/dp/B000?tag=x": "amazon.de",
		"https://WWW.Amazon.DE/dp/B000":       "amazon.de",
		"http://shop.example.org:8080/a":      "shop.example.org",
		"https://www2.example.org/":           "www2.example.org",
		"https://example.org./":               "example.org",
		"https://user@example.org/":           "example.org",
		"not a url":                           "",
		"https://":                            "",
		"%zz":                                 "",
	} {
		got := VendorFromURL(&raw)
		if want == "" && got != nil || want != "" && (got == nil || *got != want) {
			t.Errorf("%s: got %v, want %q", raw, got, want)
		}
	}
	if VendorFromURL(nil) != nil {
		t.Error("nil URL has a vendor")
	}
}
