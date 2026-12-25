package api

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// duplicateProject makes a new project of one the caller can see, an archived one too (docs/api.md,
// Projects). Everybody may create projects, so a viewer of the source may do this as well.
func (a *API) duplicateProject(w http.ResponseWriter, r *http.Request) error {
	id, _, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	in := struct {
		Key        string  `json:"key"`
		Name       string  `json:"name"`
		Tasks      bool    `json:"tasks"`
		Decisions  bool    `json:"decisions"`
		Shopping   bool    `json:"shopping"`
		Members    bool    `json:"members"`
		TargetDate *string `json:"target_date"`
	}{Tasks: true, Decisions: true, Shopping: true, Members: true}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	d := store.DuplicateProject{
		Key: normalCode(in.Key), Name: strings.TrimSpace(in.Name),
		Tasks: in.Tasks, Decisions: in.Decisions, Shopping: in.Shopping, Members: in.Members, TargetDate: in.TargetDate,
	}
	var v httpx.Validator
	checkProjectKey(&v, d.Key)
	checkSettingName(&v, d.Name, maxProjectName)
	v.Check(d.TargetDate == nil || store.ValidDate(*d.TargetDate), "target_date", msgWrongDate)
	if err := v.Err(); err != nil {
		return err
	}

	var copies []string
	done := false
	defer func() {
		if !done {
			for _, name := range copies {
				a.removeUpload(name)
			}
		}
	}()
	d.CopyFile = func(storedName string) (string, error) {
		name := newStoredName()
		copies = append(copies, name)
		err := a.copyUpload(storedName, name)
		if errors.Is(err, fs.ErrNotExist) {
			a.log.Error("the file of an attachment is missing", "file", storedName)
			return "", nil
		}
		return name, err
	}
	project, err := a.store.DuplicateProject(r.Context(), currentUser(r).ID, id, d)
	switch {
	case store.IsUniqueViolation(err):
		return httpx.Conflict("the project key %s is already in use", d.Key)
	case errors.Is(err, store.ErrNoTargetDate):
		return httpx.Invalid("target_date", "needs a target date in the project that is duplicated")
	case err != nil:
		return err
	}
	done = true
	httpx.WriteJSON(w, http.StatusCreated, project)
	return nil
}

// copyUpload copies a file of the upload directory to a new name.
func (a *API) copyUpload(from, to string) error {
	src, err := os.Open(a.uploadPath(from))
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(a.uploadPath(to), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	if err := dst.Sync(); err != nil {
		return err
	}
	return dst.Close()
}
