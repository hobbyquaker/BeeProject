package api

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
)

// Helpers to read and validate the fields of request bodies, shared by the resources.

// maxCents is the limit of a single amount: one billion in the main unit. It keeps every sum far
// away from the end of an int64, and from 2^53, where JavaScript stops counting in cents.
const maxCents = 100_000_000_000

func checkTextLength(v *httpx.Validator, field, s string, max int) {
	v.Check(utf8.RuneCountInString(s) <= max, field, fmt.Sprintf("must have at most %d characters", max))
}

// optionalText reads a nullable text; blank counts as null.
func optionalText(o httpx.Optional[string]) *string {
	s := strings.TrimSpace(o.Value)
	if s == "" {
		return nil
	}
	return &s
}

// validWebURL accepts only absolute http and https URLs: the UI turns them into links, so
// javascript: and the like must never get in.
func validWebURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}
