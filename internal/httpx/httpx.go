// Package httpx holds what every handler needs: the error type with the contract's codes,
// JSON reading and writing, partial PATCH fields and small request helpers.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

// The error codes of the contract (docs/api.md, Conventions).
const (
	CodeBadRequest      = "bad_request"
	CodeUnauthorized    = "unauthorized"
	CodeForbidden       = "forbidden"
	CodeNotFound        = "not_found"
	CodeConflict        = "conflict"
	CodeValidation      = "validation"
	CodeDependencyCycle = "dependency_cycle"
	CodeTooLarge        = "too_large"
	CodeInternal        = "internal"
)

// Error is an error that knows its HTTP status and contract code. Handlers return it; anything
// else that reaches WriteError becomes a 500 with the details only in the log.
type Error struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// BadRequest is a 400 for requests that cannot be understood (broken JSON, bad parameter).
func BadRequest(format string, args ...any) *Error {
	return &Error{Status: http.StatusBadRequest, Code: CodeBadRequest, Message: fmt.Sprintf(format, args...)}
}

// Unauthorized is the 401 for a missing or expired session.
func Unauthorized() *Error {
	return &Error{Status: http.StatusUnauthorized, Code: CodeUnauthorized, Message: "sign in to continue"}
}

// Forbidden is a 403: the caller is known but may not do this.
func Forbidden(format string, args ...any) *Error {
	return &Error{Status: http.StatusForbidden, Code: CodeForbidden, Message: fmt.Sprintf(format, args...)}
}

// NotFound is a 404. Also the answer for things in projects the caller is not a member of.
func NotFound(format string, args ...any) *Error {
	return &Error{Status: http.StatusNotFound, Code: CodeNotFound, Message: fmt.Sprintf(format, args...)}
}

// Conflict is a 409: the request is valid but the current state forbids it.
func Conflict(format string, args ...any) *Error {
	return &Error{Status: http.StatusConflict, Code: CodeConflict, Message: fmt.Sprintf(format, args...)}
}

// DependencyCycle is the 409 for a dependency that would close a cycle.
func DependencyCycle(format string, args ...any) *Error {
	return &Error{Status: http.StatusConflict, Code: CodeDependencyCycle, Message: fmt.Sprintf(format, args...)}
}

// TooLarge is a 413.
func TooLarge(format string, args ...any) *Error {
	return &Error{Status: http.StatusRequestEntityTooLarge, Code: CodeTooLarge, Message: fmt.Sprintf(format, args...)}
}

// Invalid is a 422 validation error for a single field.
func Invalid(field, message string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: CodeValidation, Message: field + ": " + message,
		Fields: map[string]string{field: message}}
}

// Validator collects field errors. The zero value is ready to use:
//
//	var v httpx.Validator
//	v.Check(in.Name != "", "name", "is required")
//	if err := v.Err(); err != nil { return err }
type Validator struct {
	fields map[string]string
	order  []string
}

// Add records an error for a field; the first message per field wins.
func (v *Validator) Add(field, message string) {
	if v.fields == nil {
		v.fields = map[string]string{}
	}
	if _, ok := v.fields[field]; !ok {
		v.fields[field] = message
		v.order = append(v.order, field)
	}
}

// Check records the error unless ok holds, and returns ok.
func (v *Validator) Check(ok bool, field, message string) bool {
	if !ok {
		v.Add(field, message)
	}
	return ok
}

// Err returns nil, or the 422 validation error with all recorded fields.
func (v *Validator) Err() error {
	if len(v.fields) == 0 {
		return nil
	}
	first := v.order[0]
	return &Error{Status: http.StatusUnprocessableEntity, Code: CodeValidation,
		Message: first + ": " + v.fields[first], Fields: v.fields}
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		slog.Error("httpx: encode response", "err", err)
		http.Error(w, `{"error":{"code":"internal","message":"internal error"}}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(append(body, '\n')) //nolint:errcheck // the client went away
}

// NoContent writes a 204.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// AsError turns any error into the *Error that is sent. Unknown errors become a 500 whose
// message hides the cause; the second result says whether that happened (so the caller logs it).
func AsError(err error) (e *Error, internal bool) {
	var he *Error
	if errors.As(err, &he) {
		return he, he.Status >= 500
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return TooLarge("the request is larger than %d bytes", tooLarge.Limit), false
	}
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "internal error"}, true
}

// WriteError sends err in the contract's error envelope and logs internal errors.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e, internal := AsError(err)
	if internal {
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	}
	WriteJSON(w, e.Status, map[string]any{"error": e})
}

// MaxBodyBytes limits JSON request bodies. Uploads have their own limit.
const MaxBodyBytes = 1 << 20

// Decode reads the JSON body into dst. Unknown keys are ignored, a missing or broken body is a
// bad_request, a body over MaxBodyBytes is too_large.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	// Required, not only checked when present: a form or a script on another site can send a body
	// without a type (or as text/plain) but never as application/json without a preflight, so
	// this is a second line behind the Origin check.
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return &Error{Status: http.StatusUnsupportedMediaType, Code: CodeBadRequest, Message: "the body must be application/json"}
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return TooLarge("the request body is larger than %d bytes", MaxBodyBytes)
		}
		return BadRequest("cannot read the request body")
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return BadRequest("the request body is empty")
	}
	if err := json.Unmarshal(body, dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			return BadRequest("%s has the wrong type", typeErr.Field)
		}
		return BadRequest("the request body is not valid JSON for this endpoint")
	}
	return nil
}

// Optional is a field of a PATCH body that tells "absent" from null from a value:
//
//	type patch struct {
//	    Title      httpx.Optional[string] `json:"title"`
//	    AssigneeID httpx.Optional[int64]  `json:"assignee_id"`
//	}
//
// Absent: Set is false. null: Set and Null are true. Otherwise Set is true and Value holds it.
type Optional[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON implements json.Unmarshaler; it is only called for keys that are present.
func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	o.Null = false
	return json.Unmarshal(data, &o.Value)
}

// HasValue reports whether the key was present with a value that is not null.
func (o Optional[T]) HasValue() bool { return o.Set && !o.Null }

// Ptr returns nil for null (or absent) and a pointer to the value otherwise: the new content
// of a nullable column once Set is known to be true.
func (o Optional[T]) Ptr() *T {
	if !o.HasValue() {
		return nil
	}
	v := o.Value
	return &v
}

// PathID reads an integer path value such as {id}. Anything that is not a positive integer is
// a not_found, as no such resource can exist.
func PathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		return 0, NotFound("not found")
	}
	return id, nil
}

// QueryBool reads a boolean query parameter (true/false/1/0), def when it is absent.
func QueryBool(r *http.Request, name string, def bool) (bool, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return false, BadRequest("%s must be true or false", name)
	}
	return v, nil
}

// QueryInt reads an integer query parameter, def when it is absent, clamped to [min, max].
func QueryInt(r *http.Request, name string, def, min, max int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, BadRequest("%s must be a number", name)
	}
	if v < min {
		v = min
	}
	if v > max {
		v = max
	}
	return v, nil
}

// QueryID reads an optional id query parameter; ok is false when it is absent.
func QueryID(r *http.Request, name string) (id int64, ok bool, err error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0, false, nil
	}
	id, perr := strconv.ParseInt(raw, 10, 64)
	if perr != nil || id < 1 {
		return 0, false, BadRequest("%s must be an id", name)
	}
	return id, true, nil
}
