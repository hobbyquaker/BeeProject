package assistant

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// render turns an answer of the API into compact text for the model: indented "key: value"
// lines in the API's own order, without what the model has no use for (ids, positions, picture
// addresses, empty values), with amounts in the main unit instead of cents, and with two kinds
// of object reduced by their shape:
//
//   - a user ({id, name, email, avatar_url}) becomes the name. E-mail addresses of users never
//     reach the model, whichever endpoint a tool reads.
//   - a task summary ({ref, title, …}) becomes one line: ref, title, status category, priority.
//
// keep names keys that are shown although they are dropped by default.
func render(raw json.RawMessage, keep ...string) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := decodeOrdered(dec)
	if err != nil {
		return "(the answer could not be read)"
	}
	r := &renderer{keep: map[string]bool{}}
	for _, k := range keep {
		r.keep[k] = true
	}
	r.value(r.reduce(v), 0, true)
	out := strings.TrimRight(r.b.String(), "\n")
	if out == "" {
		return "(none)"
	}
	return out
}

type kv struct {
	k string
	v any
}

// object is a JSON object with its keys in their order.
type object []kv

func (o object) get(k string) (any, bool) {
	for _, e := range o {
		if e.k == k {
			return e.v, true
		}
	}
	return nil, false
}

func (o object) has(k string) bool { _, ok := o.get(k); return ok }

func (o object) str(k string) string {
	v, _ := o.get(k)
	s, _ := v.(string)
	return s
}

func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := object{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				o = append(o, kv{kt.(string), v})
			}
			_, err := dec.Token()
			return o, err
		case '[':
			a := []any{}
			for dec.More() {
				v, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			_, err := dec.Token()
			return a, err
		}
	}
	return tok, nil
}

// dropped are keys the model has no use for.
var dropped = map[string]bool{
	"id": true, "project_id": true, "task_id": true, "position": true, "avatar_url": true, "email": true,
	"label_ids": true, "inherited_label_ids": true, "status_id": true, "parent_id": true, "number": true, "chosen_option_id": true,
	"created_at": true, "updated_at": true, "is_image": true, "url_raw": true, "watchers": true,
	"watching": true, "watch_reason": true, "html": true, "state_since": true,
	"option_id": true, "decision_id": true, "open_blocker_ids": true,
}

type renderer struct {
	b    strings.Builder
	keep map[string]bool
}

// reduce replaces users by their names and task summaries by one line, and drops what is
// empty or not wanted.
func (r *renderer) reduce(v any) any {
	switch x := v.(type) {
	case object:
		if x.has("avatar_url") && x.has("name") {
			return x.str("name") // a user
		}
		if x.has("ref") && (x.has("title") || x.has("restricted")) && x.has("id") && !x.has("description") {
			return summaryLine(x)
		}
		out := object{}
		for _, e := range x {
			// a service provider (only they have a trade) is shown with all contact details (D-44)
			provider := e.k == "email" && x.has("trade")
			if dropped[e.k] && !r.keep[e.k] && !provider {
				continue
			}
			// an attachment's address is of no use to the model: files are named, not read
			if e.k == "url" && x.has("filename") {
				continue
			}
			val := r.reduce(e.v)
			if empty(val) {
				continue
			}
			key := e.k
			if n, ok := val.(json.Number); ok && strings.HasSuffix(key, "_count") && n.String() == "0" {
				continue
			}
			if n, ok := val.(json.Number); ok && strings.HasSuffix(key, "_cents") {
				if cents, err := n.Int64(); err == nil {
					key, val = strings.TrimSuffix(key, "_cents"), money(cents)
				}
			}
			out = append(out, kv{key, val})
		}
		return out
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			if val := r.reduce(e); !empty(val) {
				out = append(out, val)
			}
		}
		return out
	case string:
		// a timestamp becomes a date and a time to the minute
		if len(x) >= 20 && x[10] == 'T' && strings.HasSuffix(x, "Z") {
			if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
				return t.Local().Format("2006-01-02 15:04")
			}
		}
	}
	return v
}

func empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case bool:
		return !x
	case []any:
		return len(x) == 0
	case object:
		return len(x) == 0
	}
	return false
}

// money writes cents in the main unit: 12990 → 129.90.
func money(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// summaryLine is a task summary met inside another answer.
func summaryLine(o object) string {
	if b, _ := o.get("restricted"); b == true {
		return o.str("ref") + " (in a project this person cannot see)"
	}
	parts := []string{fmt.Sprintf("%s %q", o.str("ref"), o.str("title")), o.str("status_category"), o.str("priority")}
	if v, ok := o.get("assignees"); ok {
		var names []string
		list, _ := v.([]any)
		for _, a := range list {
			if u, ok := a.(object); ok {
				names = append(names, u.str("name"))
			}
		}
		if len(names) > 0 {
			parts = append(parts, assigneesText(names))
		}
	}
	if d := o.str("due_date"); d != "" {
		parts = append(parts, "due "+d)
	}
	if r := o.str("repeat"); r != "" {
		parts = append(parts, repeatWords(r))
	}
	var notNeeded *decisionRef
	if v, ok := o.get("not_needed"); ok {
		if d, ok := v.(object); ok {
			ref := refOf(d)
			notNeeded = &ref
		}
	}
	var waiting []decisionRef
	if v, ok := o.get("waiting_decisions"); ok {
		list, _ := v.([]any)
		for _, e := range list {
			if d, ok := e.(object); ok {
				waiting = append(waiting, refOf(d))
			}
		}
	}
	if need := needText(notNeeded, waiting); need != "" {
		parts = append(parts, need)
	} else if b, _ := o.get("blocked"); b == true {
		parts = append(parts, "BLOCKED")
	}
	return strings.Join(parts, " | ")
}

func refOf(o object) decisionRef {
	text := func(k string) *string {
		if v, _ := o.get(k); v != nil {
			s := o.str(k)
			return &s
		}
		return nil
	}
	return decisionRef{Ref: o.str("ref"), Question: text("question"), Chosen: text("chosen")}
}

func scalar(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		if strings.Contains(x, "\n") {
			return "", false
		}
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		return strconv.FormatBool(x), true
	}
	return "", false
}

func (r *renderer) value(v any, depth int, top bool) {
	ind := strings.Repeat("  ", depth)
	switch x := v.(type) {
	case object:
		for _, e := range x {
			r.b.WriteString(ind)
			r.b.WriteString(e.k)
			r.b.WriteString(":")
			r.inline(e.v, depth)
		}
	case []any:
		for _, e := range x {
			if s, ok := scalar(e); ok {
				r.b.WriteString(ind + "- " + s + "\n")
				continue
			}
			if o, ok := e.(object); ok && len(o) > 0 {
				// the first key on the dash's line, the rest below it
				r.b.WriteString(ind + "- " + o[0].k + ":")
				r.inline(o[0].v, depth+1)
				r.value(o[1:], depth+1, false)
				continue
			}
			r.b.WriteString(ind + "-\n")
			r.value(e, depth+1, false)
		}
	default:
		if s, ok := scalar(v); ok {
			r.b.WriteString(ind + s + "\n")
		} else if s, ok := v.(string); ok {
			r.block(s, depth)
		}
	}
}

// inline writes a key's value: on the key's line when it is short, below it otherwise.
func (r *renderer) inline(v any, depth int) {
	if s, ok := scalar(v); ok {
		r.b.WriteString(" " + s + "\n")
		return
	}
	if s, ok := v.(string); ok {
		r.b.WriteString("\n")
		r.block(s, depth+1)
		return
	}
	if a, ok := v.([]any); ok {
		// a list of short scalars stays on the line
		parts, short := []string{}, true
		for _, e := range a {
			s, ok := scalar(e)
			if !ok || len(s) > 40 {
				short = false
				break
			}
			parts = append(parts, s)
		}
		if short && len(parts) <= 8 {
			r.b.WriteString(" " + strings.Join(parts, ", ") + "\n")
			return
		}
	}
	r.b.WriteString("\n")
	r.value(v, depth+1, false)
}

// block writes a text of several lines, indented.
func (r *renderer) block(s string, depth int) {
	ind := strings.Repeat("  ", depth)
	for _, line := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		r.b.WriteString(ind + line + "\n")
	}
}
