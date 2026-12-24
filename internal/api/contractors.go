package api

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Limits of a contractor's texts, in characters.
const (
	maxContractorName    = 200
	maxContractorShort   = 200 // trade, contact person, phone, e-mail
	maxContractorWebsite = 4096
	maxContractorAddress = 1000
	maxContractorNote    = 20000
)

// Contractors (docs/api.md, Contractors and commissions): the address book of the instance,
// open to every signed-in user.
func (a *API) registerContractorRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /contractors", a.listContractors)
	a.route(mux, "POST /contractors", a.createContractor)
	a.route(mux, "PATCH /contractors/{id}", a.updateContractor)
	a.route(mux, "DELETE /contractors/{id}", a.deleteContractor)
	a.route(mux, "GET /contractors/{id}/commissions", a.contractorCommissions)
}

// contractorInput is the body of create and update.
type contractorInput struct {
	Name          httpx.Optional[string] `json:"name"`
	Trade         httpx.Optional[string] `json:"trade"`
	ContactPerson httpx.Optional[string] `json:"contact_person"`
	Phone         httpx.Optional[string] `json:"phone"`
	Email         httpx.Optional[string] `json:"email"`
	Website       httpx.Optional[string] `json:"website"`
	Address       httpx.Optional[string] `json:"address"`
	Note          httpx.Optional[string] `json:"note"`
}

// apply puts the fields that are present into f and validates the result.
func (in *contractorInput) apply(f *store.ContractorFields) error {
	var v httpx.Validator
	if in.Name.Set {
		f.Name = strings.TrimSpace(in.Name.Value)
	}
	if v.Check(f.Name != "", "name", "is required") {
		checkTextLength(&v, "name", f.Name, maxContractorName)
	}
	text := func(field string, in httpx.Optional[string], to **string, max int) {
		if !in.Set {
			return
		}
		if *to = optionalText(in); *to != nil {
			checkTextLength(&v, field, **to, max)
		}
	}
	text("trade", in.Trade, &f.Trade, maxContractorShort)
	text("contact_person", in.ContactPerson, &f.ContactPerson, maxContractorShort)
	text("phone", in.Phone, &f.Phone, maxContractorShort)
	text("email", in.Email, &f.Email, maxContractorShort)
	text("website", in.Website, &f.Website, maxContractorWebsite)
	text("address", in.Address, &f.Address, maxContractorAddress)
	text("note", in.Note, &f.Note, maxContractorNote)
	if in.Email.Set && f.Email != nil {
		addr, err := mail.ParseAddress(*f.Email)
		v.Check(err == nil && addr.Address == *f.Email, "email", "must be an e-mail address")
	}
	if in.Website.Set && f.Website != nil {
		v.Check(validWebURL(*f.Website), "website", "must be a complete http or https address")
	}
	return v.Err()
}

func (a *API) listContractors(w http.ResponseWriter, r *http.Request) error {
	list, err := a.store.Contractors(r.Context(), a.store.DB(), r.URL.Query().Get("q"))
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (a *API) createContractor(w http.ResponseWriter, r *http.Request) error {
	var in contractorInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	var f store.ContractorFields
	if err := in.apply(&f); err != nil {
		return err
	}
	c, err := a.store.CreateContractor(r.Context(), currentUser(r).ID, f)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

func (a *API) updateContractor(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in contractorInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, err := a.store.UpdateContractor(r.Context(), currentUser(r).ID, id, in.apply)
	if err != nil {
		return contractorError(err)
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

func (a *API) deleteContractor(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := a.store.DeleteContractor(r.Context(), id); err != nil {
		return contractorError(err)
	}
	httpx.NoContent(w)
	return nil
}

// contractorCommissions shows where the contractor was commissioned before, as far as the caller
// may see it. Nothing hints at commissions in projects of others.
func (a *API) contractorCommissions(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	ctx, db := r.Context(), a.store.DB()
	if _, err := a.store.Contractor(ctx, db, id); err != nil {
		return contractorError(err)
	}
	list, tasks, err := a.store.ContractorCommissions(ctx, db, id, currentUser(r).ID)
	if err != nil {
		return err
	}
	out := []commissionWithTask{}
	for i := range list {
		if task := tasks[list[i].TaskID]; task != nil { // nil: deleted between the two queries
			out = append(out, commissionWithTask{&list[i], task})
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func contractorError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("contractor not found")
	case store.IsForeignKeyViolation(err):
		// Not how many or where: they may be in projects the caller cannot see.
		return httpx.Conflict("the contractor is still used by commissions")
	}
	return err
}
