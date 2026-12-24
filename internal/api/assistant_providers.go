package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/hobbyquaker/BeeProject/internal/assistant"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Service providers in proposals (D-34): create_provider and update_provider on the address
// book, checked and written like the operations of assistant_ops.go.
//
// A wrong phone number is worse than none, so every contact detail must say where it comes from.
// A source that is a web page must be one this conversation really found or opened; the card
// shows it, and what came from the web leaves a line with its pages in the provider's note.

// providerDetails are the fields of the address book besides name and note, in the card's order.
var providerDetails = []string{"trade", "contact_person", "phone", "email", "website", "address"}

// providerWords name the details in the note's line about its sources.
var providerWords = map[string]assistant.Words{
	"trade":          {De: "Art", En: "kind of service"},
	"contact_person": {De: "Ansprechpartner", En: "contact person"},
	"phone":          {De: "Telefon", En: "phone"},
	"email":          {De: "E-Mail", En: "e-mail"},
	"website":        {De: "Webseite", En: "website"},
	"address":        {De: "Adresse", En: "address"},
}

func providerField(p *store.Contractor, field string) any {
	var v *string
	switch field {
	case "name":
		return p.Name
	case "trade":
		v = p.Trade
	case "contact_person":
		v = p.ContactPerson
	case "phone":
		v = p.Phone
	case "email":
		v = p.Email
	case "website":
		v = p.Website
	case "address":
		v = p.Address
	case "note":
		v = p.Note
	}
	return ptrValue(v)
}

func providerText(p *store.Contractor, field string) string {
	s, _ := providerField(p, field).(string)
	return s
}

// sameName compares names of service providers as people do.
func sameName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

func (c *opCheck) addressBook() ([]store.Contractor, error) {
	if c.book == nil {
		list := []store.Contractor{}
		if err := c.get("/contractors", &list); err != nil {
			return nil, err
		}
		c.book = list
	}
	return c.book, nil
}

// known notes an existing provider the operation being checked relies on (plannedOp.Providers).
func (c *opCheck) known(p *store.Contractor) {
	if c.providers == nil {
		c.providers = map[string]string{}
	}
	c.providers[fmt.Sprint(p.ID)] = providerStamp(p)
}

// providerStamp tells a provider from a later one that got the same row id.
func providerStamp(p *store.Contractor) string {
	raw, _ := json.Marshal(p.CreatedAt)
	return string(raw)
}

// provider finds the service provider an operation names: one this batch creates,
// or one of the address book. Without an exact name the only one the search finds will do;
// byName asks that the words stand in its name, not just anywhere in its entry.
func (c *opCheck) provider(name string, byName bool) (made *newProvider, p *store.Contractor, err error) {
	for i, n := range c.newProviders {
		if sameName(n.name, name) {
			return &c.newProviders[i], nil, nil
		}
	}
	book, err := c.addressBook()
	if err != nil {
		return nil, nil, err
	}
	for i := range book {
		if sameName(book[i].Name, name) {
			c.known(&book[i])
			return nil, &book[i], nil
		}
	}
	for i, n := range c.newProviders {
		if hasWords(n.name, name) {
			return &c.newProviders[i], nil, nil
		}
	}
	var found []store.Contractor
	if err := c.get("/contractors?q="+url.QueryEscape(name), &found); err != nil {
		return nil, nil, err
	}
	if byName {
		found = slices.DeleteFunc(found, func(p store.Contractor) bool { return !hasWords(p.Name, name) })
	}
	if len(found) == 1 {
		c.known(&found[0])
		return nil, &found[0], nil
	}
	hint := "list_providers shows who is known, and create_provider earlier in the same batch adds one; or leave provider out while nobody is found"
	if len(found) > 0 {
		var names []string
		for _, x := range found {
			names = append(names, x.Name)
		}
		hint = "did you mean one of: " + strings.Join(names, ", ") + "?"
	}
	return nil, nil, refusal("provider: there is no service provider %q; %s", name, hint)
}

func hasWords(text, words string) bool {
	text = strings.ToLower(text)
	for _, w := range strings.Fields(strings.ToLower(words)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// freeName refuses a name the address book or this batch has already. except is the provider
// being renamed.
func (c *opCheck) freeName(name string, except int64) error {
	for _, n := range c.newProviders {
		if sameName(n.name, name) {
			return refusal("name: %q is created earlier in this batch already", name)
		}
	}
	book, err := c.addressBook()
	if err != nil {
		return err
	}
	for _, p := range book {
		if p.ID != except && sameName(p.Name, name) {
			return refusal("name: there is a service provider %q already. Complete that one with update_provider (provider: %q). Only if this is another business of the same name, tell them apart in the name, like %q", p.Name, p.Name, p.Name+" (place)")
		}
	}
	return nil
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

// similar finds a provider that may be the same business under another name: the same website or
// phone number, or a name that holds the other's words ("Maler Müller", "Maler Müller GmbH").
func (c *opCheck) similar(name, phone, website string) string {
	tail := func(s string) string { // the number without country and area code notation
		if d := digits(s); len(d) >= 7 {
			return d[len(d)-7:]
		}
		return ""
	}
	for i := range c.book {
		p := &c.book[i]
		site := providerText(p, "website")
		switch {
		case hasWords(p.Name, name), hasWords(name, p.Name):
		case tail(phone) != "" && tail(phone) == tail(providerText(p, "phone")):
		case ownSite(site, website):
		default:
			continue
		}
		return p.Name
	}
	return ""
}

// ownSite says whether a page belongs to a website: the same host, unless the "website" is
// itself an entry deep inside another site (a directory).
func ownSite(website, page string) bool {
	u, err := url.Parse(website)
	host := assistant.PageHost(website)
	return err == nil && host != "" && host == assistant.PageHost(page) && strings.Count(strings.Trim(u.Path, "/"), "/") == 0
}

// source reads where a detail comes from. website is the provider's, as it will be.
func (c *opCheck) source(field string, sources map[string]any, website string) (*assistant.FieldSource, error) {
	said, _ := sources[field].(string)
	said = strings.TrimSpace(said)
	switch strings.ToLower(said) {
	case "":
		if field == "trade" {
			return nil, nil
		}
		return nil, refusal("sources.%s is missing: name the address of the web page you read the %s on, \"person\" when the person said it, or \"beeproject\" when it stands in a task, note or page here. If it is none of these it is a guess: leave %s out", field, field, field)
	case "person":
		return &assistant.FieldSource{Kind: assistant.SourcePerson}, nil
	case "beeproject":
		return &assistant.FieldSource{Kind: assistant.SourceApp}, nil
	}
	page, ok := c.in.Pages.Find(said)
	if !ok {
		hint := "name the page you really read it on, or leave the detail out"
		if len(c.in.Pages) == 0 {
			hint = "no web page was read in this conversation; leave out what neither the person said nor BeeProject holds, and say that it is missing"
		} else if near := c.in.Pages.OnHost(said); len(near) > 0 {
			hint = "seen there: " + strings.Join(near[:min(len(near), 5)], ", ")
		}
		return nil, refusal("sources.%s: %q is not a page this conversation searched or opened; %s", field, said, hint)
	}
	src := &assistant.FieldSource{Kind: assistant.SourceWeb, URL: page.URL, Title: page.Title}
	if ownSite(website, page.URL) {
		src.Kind = assistant.SourceOwnSite
	}
	return src, nil
}

// providerFields reads the details of an operation into a request body and the card's lines.
// cur is the provider as it is (nil for a new one): only what differs is written.
func (c *opCheck) providerFields(args opArgs, cur *store.Contractor) (map[string]any, []assistant.FieldChange, []assistant.TextChange, error) {
	body := map[string]any{}
	var fields []assistant.FieldChange
	was := cur
	if was == nil {
		was = &store.Contractor{}
	}
	sources, _ := args["sources"].(map[string]any)
	website := providerText(was, "website")
	if w := args.str("website"); w != "" {
		website = w
	}
	for _, f := range providerDetails {
		v := args.str(f)
		if v == "" || v == providerText(was, f) {
			continue // an empty value is a field left out, not one to clear
		}
		fc := assistant.FieldChange{Field: f, To: v}
		if from := providerField(was, f); from != nil {
			fc.From = from
		}
		if strings.EqualFold(v, "none") {
			if fc.From == nil {
				continue
			}
			body[f], fc.To = nil, nil
			fields = append(fields, fc)
			continue
		}
		src, err := c.source(f, sources, website)
		if err != nil {
			return nil, nil, nil, err
		}
		body[f], fc.Source = v, src
		fields = append(fields, fc)
	}
	note := providerText(was, "note")
	old := note
	if n := args.str("note"); n != "" {
		if note = n; strings.EqualFold(n, "none") {
			note = ""
		}
	}
	if line := sourcesLine(c.in.Lang, c.in.Now, fields); line != "" && !strings.Contains(note, line) {
		note = strings.TrimSpace(note + "\n\n" + line)
	}
	var texts []assistant.TextChange
	if note != old {
		body["note"] = note
		texts = []assistant.TextChange{{Field: "note", Old: old, New: note}}
	}
	return body, fields, texts, nil
}

// sourcesLine is what the note keeps of the web pages the details come from, so that everybody
// who opens the address book later can check them: the card is seen by one person only.
func sourcesLine(lang string, now time.Time, fields []assistant.FieldChange) string {
	var order []string
	from := map[string][]string{}
	for _, f := range fields {
		if f.Source == nil || f.Source.URL == "" {
			continue
		}
		if from[f.Source.URL] == nil {
			order = append(order, f.Source.URL)
		}
		w := providerWords[f.Field].En
		if lang == "de" {
			w = providerWords[f.Field].De
		}
		from[f.Source.URL] = append(from[f.Source.URL], w)
	}
	if len(order) == 0 {
		return ""
	}
	parts := make([]string, len(order))
	for i, u := range order {
		parts[i] = u + " (" + strings.Join(from[u], ", ") + ")"
	}
	if lang == "de" {
		return "Quelle (" + now.Format("02.01.2006") + "): " + strings.Join(parts, ", ")
	}
	return "Source (" + now.Format("2006-01-02") + "): " + strings.Join(parts, ", ")
}

func (c *opCheck) createProvider(args opArgs) (*assistant.Item, *plannedOp, error) {
	name := args.str("name")
	if name == "" {
		return nil, nil, refusal("name is missing: the business's name")
	}
	if err := c.freeName(name, 0); err != nil {
		return nil, nil, err
	}
	body, fields, texts, err := c.providerFields(args, nil)
	if err != nil {
		return nil, nil, err
	}
	body["name"] = name
	if err := validate(body, func(in *contractorInput) error { return in.apply(&store.ContractorFields{}) }); err != nil {
		return nil, nil, err
	}
	item := &assistant.Item{Op: "create_provider", Title: name, Fields: fields, Texts: texts}
	if s := c.similar(name, args.str("phone"), args.str("website")); s != "" {
		item.Similar = s
		c.hints = append(c.hints, fmt.Sprintf("%q looks like %q, which is in the address book already; the card says so. If it is the same business, tell the person and propose update_provider instead", name, s))
	}
	// "#" cannot occur in the as-name of a task
	as := fmt.Sprintf("provider#%d", len(c.newProviders)+1)
	c.newProviders = append(c.newProviders, newProvider{name, as})
	return item, &plannedOp{Op: "create_provider", Method: http.MethodPost, Path: "/contractors", Body: body, As: as}, nil
}

func (c *opCheck) updateProvider(args opArgs) (*assistant.Item, *plannedOp, error) {
	name := args.str("provider")
	if name == "" {
		return nil, nil, refusal("provider is missing: the name of the service provider to change (list_providers)")
	}
	made, cur, err := c.provider(name, true)
	if err != nil {
		return nil, nil, err
	}
	if made != nil {
		return nil, nil, refusal("%q is created in this batch: set its details in its create_provider", name)
	}
	if slices.Contains(c.changedProviders, cur.ID) {
		return nil, nil, refusal("%q is changed earlier in this batch: put all its changes into one operation", cur.Name)
	}
	body, fields, texts, err := c.providerFields(args, cur)
	if err != nil {
		return nil, nil, err
	}
	if n := args.str("name"); n != "" && n != cur.Name {
		if err := c.freeName(n, cur.ID); err != nil {
			return nil, nil, err
		}
		body["name"] = n
		fields = append([]assistant.FieldChange{{Field: "name", From: cur.Name, To: n}}, fields...)
	}
	if len(body) == 0 {
		return nil, nil, refusal("%q is like that already: nothing to change", cur.Name)
	}
	if err := validate(body, func(in *contractorInput) error { f := cur.ContractorFields; return in.apply(&f) }); err != nil {
		return nil, nil, err
	}
	c.changedProviders = append(c.changedProviders, cur.ID)
	before := map[string]any{}
	for f := range body {
		before[f] = providerField(cur, f)
	}
	item := &assistant.Item{Op: "update_provider", Target: &assistant.Target{Kind: "provider", Title: cur.Name}, Fields: fields, Texts: texts}
	return item, &plannedOp{Op: "update_provider", Method: http.MethodPatch, Path: fmt.Sprintf("/contractors/%d", cur.ID), Body: body, ID: cur.ID, Before: before}, nil
}

// providers reads the address book as it is now, by id.
func (r *opRun) providers() (map[int64]*store.Contractor, error) {
	var list []store.Contractor
	if err := r.do(http.MethodGet, "/contractors", nil, &list); err != nil {
		return nil, err
	}
	out := make(map[int64]*store.Contractor, len(list))
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out, nil
}

// sameProviders checks that the existing providers an operation names are still those.
func (r *opRun) sameProviders(op *plannedOp) error {
	if len(op.Providers) == 0 {
		return nil
	}
	book, err := r.providers()
	if err != nil {
		return err
	}
	for id, stamp := range op.Providers {
		var n int64
		fmt.Sscan(id, &n) //nolint:errcheck // 0 when there is none
		if p := book[n]; p == nil || providerStamp(p) != stamp {
			return errors.New("the service provider is not there any more")
		}
	}
	return nil
}

func (r *opRun) applyProvider(op *plannedOp, item *assistant.Item, path string, body map[string]any) error {
	book, err := r.providers()
	if err != nil {
		return err
	}
	if name, ok := body["name"].(string); ok {
		for _, p := range book {
			if p.ID != op.ID && sameName(p.Name, name) {
				return fmt.Errorf("there is a service provider %q by now", p.Name)
			}
		}
	}
	var now store.Contractor
	if op.Op == "create_provider" {
		if err := r.do(op.Method, path, body, &now); err != nil {
			return err
		}
		op.ID, op.Stamp = now.ID, providerPrint(&now)
		r.ids[op.As] = now.ID
	} else {
		for f, was := range op.Before {
			if !sameJSON(providerField(book[op.ID], f), was) {
				return errors.New("the service provider was changed since the proposal was made; ask for a new proposal")
			}
		}
		if err := r.do(op.Method, path, body, &now); err != nil {
			return err
		}
		op.After = map[string]any{}
		for f := range body {
			op.After[f] = providerField(&now, f)
		}
	}
	op.Done = true
	item.Result = &assistant.Target{Kind: "provider", Title: now.Name}
	return nil
}

// providerPrint says whether anything about a provider the batch created changed since.
func providerPrint(p *store.Contractor) string {
	raw, _ := json.Marshal(p)
	return string(raw)
}

func (r *opRun) undoProvider(op *plannedOp, fresh bool) (note string, err error) {
	book, err := r.providers()
	if err != nil {
		return "", err
	}
	cur := book[op.ID]
	if op.Op == "create_provider" {
		if cur == nil {
			return "", nil
		}
		if !fresh && providerPrint(cur) != op.Stamp {
			return "it was changed since", nil
		}
		err := r.do(http.MethodDelete, fmt.Sprintf("/contractors/%d", op.ID), nil, nil)
		var ae *assistant.APIError
		if errors.As(err, &ae) && ae.Status == http.StatusConflict {
			return "it is used by a booking", nil
		}
		if gone(err) {
			err = nil
		}
		return "", err
	}
	if cur == nil || providerStamp(cur) != op.Providers[fmt.Sprint(op.ID)] {
		return "the service provider is gone", nil
	}
	back, changed := takeBack(op, func(f string) any { return providerField(cur, f) })
	if len(back) > 0 {
		if err := r.do(http.MethodPatch, fmt.Sprintf("/contractors/%d", op.ID), back, nil); err != nil {
			return "", err
		}
	}
	return changed, nil
}
