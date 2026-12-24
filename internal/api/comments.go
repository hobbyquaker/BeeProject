package api

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// maxCommentLength is in characters.
const maxCommentLength = 50_000

// Comments (docs/api.md, Comments and activity).
func (a *API) registerCommentRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /tasks/{id}/comments", a.listComments)
	a.route(mux, "POST /tasks/{id}/comments", a.createComment)
	a.route(mux, "PATCH /comments/{id}", a.updateComment)
	a.route(mux, "DELETE /comments/{id}", a.deleteComment)
}

func (a *API) listComments(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleViewer)
	if err != nil {
		return err
	}
	list, err := a.store.Comments(r.Context(), a.store.DB(), taskID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createComment(w http.ResponseWriter, r *http.Request) error {
	taskID, projectID, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	body, err := decodeCommentBody(w, r)
	if err != nil {
		return err
	}
	c, err := a.store.CreateComment(r.Context(), projectID, taskID, currentUser(r).ID, body)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

func (a *API) updateComment(w http.ResponseWriter, r *http.Request) error {
	c, _, err := a.pathComment(r)
	if err != nil {
		return err
	}
	if c.Author.ID != currentUser(r).ID {
		return httpx.Forbidden("only the author can edit a comment")
	}
	body, err := decodeCommentBody(w, r)
	if err != nil {
		return err
	}
	if c, err = a.store.UpdateComment(r.Context(), c.ID, currentUser(r).ID, body); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

func (a *API) deleteComment(w http.ResponseWriter, r *http.Request) error {
	c, role, err := a.pathComment(r)
	if err != nil {
		return err
	}
	if c.Author.ID != currentUser(r).ID && role != store.RoleOwner {
		return httpx.Forbidden("only the author or an owner of the project can delete a comment")
	}
	if err := a.store.DeleteComment(r.Context(), c.ID, currentUser(r).ID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// pathComment loads the comment {id} for a change; the caller must be at least a member.
func (a *API) pathComment(r *http.Request) (*store.Comment, store.Role, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, "", err
	}
	c, err := a.store.Comment(r.Context(), a.store.DB(), id)
	if err != nil {
		return nil, "", err
	}
	role, err := a.requireResourceRole(r, c.ProjectID, store.RoleMember)
	return c, role, err
}

func decodeCommentBody(w http.ResponseWriter, r *http.Request) (string, error) {
	var in struct {
		Body string `json:"body"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return "", err
	}
	body := strings.TrimRight(in.Body, " \t\r\n")
	var v httpx.Validator
	v.Check(strings.TrimSpace(body) != "", "body", "is required")
	v.Check(utf8.RuneCountInString(body) <= maxCommentLength, "body", "is too long")
	return body, v.Err()
}
