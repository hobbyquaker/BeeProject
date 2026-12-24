package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOptional(t *testing.T) {
	type patch struct {
		Title    Optional[string]  `json:"title"`
		Assignee Optional[int64]   `json:"assignee_id"`
		Due      Optional[string]  `json:"due_date"`
		Labels   Optional[[]int64] `json:"label_ids"`
	}
	var p patch
	if err := json.Unmarshal([]byte(`{"title":"x","assignee_id":null,"label_ids":[1,2]}`), &p); err != nil {
		t.Fatal(err)
	}
	if !p.Title.Set || p.Title.Null || p.Title.Value != "x" || !p.Title.HasValue() {
		t.Errorf("title: %+v", p.Title)
	}
	if !p.Assignee.Set || !p.Assignee.Null || p.Assignee.Ptr() != nil {
		t.Errorf("assignee: %+v", p.Assignee)
	}
	if p.Due.Set || p.Due.HasValue() {
		t.Errorf("due: %+v", p.Due)
	}
	if got := p.Labels.Ptr(); got == nil || len(*got) != 2 {
		t.Errorf("labels: %+v", p.Labels)
	}
	if err := json.Unmarshal([]byte(`{"assignee_id":"seven"}`), &p); err == nil {
		t.Error("a string was accepted for a number")
	}
}

func TestDecode(t *testing.T) {
	type in struct {
		Name string `json:"name"`
		N    int    `json:"n"`
	}
	tests := []struct {
		name, body, ctype string
		wantStatus        int
	}{
		{"ok", `{"name":"a","n":1,"extra":true}`, "application/json; charset=utf-8", 0},
		{"no content type", `{"name":"a"}`, "", 415},
		{"text", `{"name":"a"}`, "text/plain", 415},
		{"empty", ``, "application/json", 400},
		{"broken", `{"name":`, "application/json", 400},
		{"wrong type", `{"n":"x"}`, "application/json", 400},
		{"form", `name=a`, "application/x-www-form-urlencoded", 415},
		{"huge", `{"name":"` + strings.Repeat("a", MaxBodyBytes) + `"}`, "application/json", 413},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(tt.body))
			if tt.ctype != "" {
				r.Header.Set("Content-Type", tt.ctype)
			}
			var v in
			err := Decode(httptest.NewRecorder(), r, &v)
			if tt.wantStatus == 0 {
				if err != nil || v.Name != "a" {
					t.Fatalf("err = %v, v = %+v", err, v)
				}
				return
			}
			var he *Error
			if !errors.As(err, &he) || he.Status != tt.wantStatus {
				t.Fatalf("err = %v, want status %d", err, tt.wantStatus)
			}
		})
	}
}

func TestWriteError(t *testing.T) {
	var v Validator
	v.Check(false, "name", "is required")
	v.Check(true, "key", "never recorded")
	v.Add("name", "second message is dropped")
	tests := []struct {
		err        error
		wantStatus int
		wantBody   string
	}{
		{NotFound("no such task"), 404, `{"error":{"code":"not_found","message":"no such task"}}`},
		{fmt.Errorf("wrapped: %w", Conflict("the last owner cannot leave")), 409, `{"error":{"code":"conflict","message":"the last owner cannot leave"}}`},
		{DependencyCycle("cycle"), 409, `{"error":{"code":"dependency_cycle","message":"cycle"}}`},
		{v.Err(), 422, `{"error":{"code":"validation","message":"name: is required","fields":{"name":"is required"}}}`},
		{Invalid("key", "is taken"), 422, `{"error":{"code":"validation","message":"key: is taken","fields":{"key":"is taken"}}}`},
		{Unauthorized(), 401, `{"error":{"code":"unauthorized","message":"sign in to continue"}}`},
		{errors.New("sql: connection is on fire"), 500, `{"error":{"code":"internal","message":"internal error"}}`},
		{&http.MaxBytesError{Limit: 10}, 413, `{"error":{"code":"too_large","message":"the request is larger than 10 bytes"}}`},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		WriteError(w, httptest.NewRequest("GET", "/x", nil), tt.err)
		if w.Code != tt.wantStatus || strings.TrimSpace(w.Body.String()) != tt.wantBody {
			t.Errorf("%v:\n got %d %s\nwant %d %s", tt.err, w.Code, w.Body.String(), tt.wantStatus, tt.wantBody)
		}
	}
	var empty Validator
	if empty.Err() != nil {
		t.Error("an empty validator returned an error")
	}
}

func TestRequestHelpers(t *testing.T) {
	mux := http.NewServeMux()
	var gotID int64
	var gotErr error
	mux.HandleFunc("GET /tasks/{id}", func(w http.ResponseWriter, r *http.Request) { gotID, gotErr = PathID(r, "id") })
	for path, want := range map[string]int64{"/tasks/42": 42, "/tasks/abc": 0, "/tasks/-1": 0, "/tasks/0": 0} {
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
		if gotID != want || (want == 0) != (gotErr != nil) {
			t.Errorf("%s: id = %d, err = %v", path, gotID, gotErr)
		}
	}
	r := httptest.NewRequest("GET", "/?done=false&limit=500&p=7&bad=x", nil)
	if v, err := QueryBool(r, "done", true); err != nil || v {
		t.Errorf("QueryBool = %v, %v", v, err)
	}
	if v, _ := QueryBool(r, "missing", true); !v {
		t.Error("QueryBool default")
	}
	if _, err := QueryBool(r, "bad", true); err == nil {
		t.Error("QueryBool accepted x")
	}
	if v, err := QueryInt(r, "limit", 20, 1, 100); err != nil || v != 100 {
		t.Errorf("QueryInt = %d, %v", v, err)
	}
	if id, ok, err := QueryID(r, "p"); err != nil || !ok || id != 7 {
		t.Errorf("QueryID = %d, %v, %v", id, ok, err)
	}
	if _, ok, err := QueryID(r, "missing"); ok || err != nil {
		t.Error("QueryID missing")
	}
	if _, _, err := QueryID(r, "bad"); err == nil {
		t.Error("QueryID accepted x")
	}
}
