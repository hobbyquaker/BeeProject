package api

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/httpx"
	"github.com/hobbyquaker/BeeProject/internal/store"
	"github.com/hobbyquaker/BeeProject/internal/todo"
)

// Limits of a shopping item. Its line total is limited by maxCents.
const (
	maxShoppingName     = 300
	maxShoppingVendor   = 100
	maxShoppingURL      = 4096
	maxShoppingNote     = 20000
	maxShoppingQuantity = 1_000_000
)

// Shopping lists (docs/api.md, Shopping lists). Roadmap item 19.
func (a *API) registerShoppingRoutes(mux *http.ServeMux) {
	a.route(mux, "GET /tasks/{id}/shopping-items", a.listShoppingItems)
	a.route(mux, "POST /tasks/{id}/shopping-items", a.createShoppingItem)
	a.route(mux, "PATCH /shopping-items/{id}", a.updateShoppingItem)
	a.route(mux, "POST /shopping-items/{id}/move", a.moveShoppingItem)
	a.route(mux, "DELETE /shopping-items/{id}", a.deleteShoppingItem)
	a.route(mux, "GET /projects/{id}/shopping", a.projectShopping)
}

// shoppingInput is the body of create and update.
type shoppingInput struct {
	Name           httpx.Optional[string] `json:"name"`
	URL            httpx.Optional[string] `json:"url"`
	Vendor         httpx.Optional[string] `json:"vendor"`
	Quantity       httpx.Optional[int64]  `json:"quantity"`
	UnitPriceCents httpx.Optional[int64]  `json:"unit_price_cents"`
	Note           httpx.Optional[string] `json:"note"`
	State          httpx.Optional[string] `json:"state"`
}

// apply puts the fields that are present into f and validates the result.
func (in *shoppingInput) apply(f *store.ShoppingFields) error {
	var v httpx.Validator
	if in.Name.Set {
		f.Name = strings.TrimSpace(in.Name.Value)
	}
	if v.Check(f.Name != "", "name", "is required") {
		checkTextLength(&v, "name", f.Name, maxShoppingName)
	}
	if in.URL.Set {
		f.URL = optionalText(in.URL)
		if f.URL != nil {
			v.Check(validWebURL(*f.URL), "url", "must be a complete http or https address")
			checkTextLength(&v, "url", *f.URL, maxShoppingURL)
		}
	}
	if in.Vendor.Set {
		f.Vendor = optionalText(in.Vendor)
		if f.Vendor != nil {
			checkTextLength(&v, "vendor", *f.Vendor, maxShoppingVendor)
		}
	}
	if in.Note.Set {
		f.Note = optionalText(in.Note)
		if f.Note != nil {
			checkTextLength(&v, "note", *f.Note, maxShoppingNote)
		}
	}
	if in.State.Set {
		f.State = in.State.Value
		v.Check(store.ValidShoppingState(f.State), "state", "must be open, ordered or bought")
	}
	if in.Quantity.Set {
		f.Quantity = in.Quantity.Value
	}
	if in.UnitPriceCents.Set {
		f.UnitPriceCents = in.UnitPriceCents.Ptr()
	}
	quantityOK := v.Check(f.Quantity >= 1 && f.Quantity <= maxShoppingQuantity, "quantity",
		fmt.Sprintf("must be a whole number from 1 to %d", maxShoppingQuantity))
	if p := f.UnitPriceCents; p != nil {
		if v.Check(*p >= 0, "unit_price_cents", "must not be negative") && quantityOK {
			// Divided, not multiplied: the product of unchecked values could overflow.
			v.Check(*p <= maxCents/f.Quantity, "unit_price_cents", "is too large")
		}
	}
	return v.Err()
}

func (a *API) listShoppingItems(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleViewer)
	if err != nil {
		return err
	}
	items, err := a.store.TaskShoppingItems(r.Context(), a.store.DB(), taskID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, items)
	return nil
}

func (a *API) createShoppingItem(w http.ResponseWriter, r *http.Request) error {
	taskID, _, _, err := a.pathTask(r, store.RoleMember)
	if err != nil {
		return err
	}
	var in shoppingInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	// null means "the default" for a new item.
	in.Quantity.Set = in.Quantity.HasValue()
	in.State.Set = in.State.HasValue()
	f := store.ShoppingFields{Quantity: 1, State: store.ShoppingOpen}
	if err := in.apply(&f); err != nil {
		return err
	}
	item, err := a.store.CreateShoppingItem(r.Context(), currentUser(r).ID, taskID, f)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
	return nil
}

// pathShoppingItem reads the {id} path value as a shopping item id and checks that the caller
// may change it. An unknown item and one in a project of others are the same 404.
func (a *API) pathShoppingItem(r *http.Request) (int64, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return 0, err
	}
	item, err := a.store.ShoppingItem(r.Context(), a.store.DB(), id)
	if err == nil {
		_, _, err = a.requireTaskRole(r, item.TaskID, store.RoleMember)
	}
	var he *httpx.Error
	if errors.Is(err, store.ErrNotFound) || errors.As(err, &he) && he.Code == httpx.CodeNotFound {
		return 0, httpx.NotFound("shopping item not found")
	}
	return id, err
}

func (a *API) updateShoppingItem(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathShoppingItem(r)
	if err != nil {
		return err
	}
	var in shoppingInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	item, err := a.store.UpdateShoppingItem(r.Context(), currentUser(r).ID, id, in.apply)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, item)
	return nil
}

func (a *API) moveShoppingItem(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathShoppingItem(r)
	if err != nil {
		return err
	}
	var in struct {
		BeforeID httpx.Optional[int64] `json:"before_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if !in.BeforeID.Set {
		return httpx.Invalid("before_id", "is required (null for the end of the list)")
	}
	item, ok, err := a.store.MoveShoppingItem(r.Context(), currentUser(r).ID, id, in.BeforeID.Ptr())
	if err != nil {
		return err
	}
	if !ok {
		return httpx.Invalid("before_id", "is not an item of the same task")
	}
	httpx.WriteJSON(w, http.StatusOK, item)
	return nil
}

func (a *API) deleteShoppingItem(w http.ResponseWriter, r *http.Request) error {
	id, err := a.pathShoppingItem(r)
	if err != nil {
		return err
	}
	if err := a.store.DeleteShoppingItem(r.Context(), currentUser(r).ID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// The overview.

type shoppingOverview struct {
	Currency string          `json:"currency"`
	Totals   shoppingTotals  `json:"totals"`
	Groups   []shoppingGroup `json:"groups"`
}

type shoppingTotals struct {
	OpenCents         int64 `json:"open_cents"`
	OrderedCents      int64 `json:"ordered_cents"`
	BoughtCents       int64 `json:"bought_cents"`
	OpenUnpricedCount int   `json:"open_unpriced_count"`
	NextCents         int64 `json:"next_cents"`
}

type shoppingGroup struct {
	Task              *store.TaskSummary   `json:"task"`
	Parent            *store.TaskSummary   `json:"parent"`
	EffectivePriority store.Priority       `json:"effective_priority"`
	Next              bool                 `json:"next"`
	Items             []store.ShoppingItem `json:"items"`
	OpenCents         int64                `json:"open_cents"`
}

func (a *API) projectShopping(w http.ResponseWriter, r *http.Request) error {
	projectID, _, err := a.pathProject(r, store.RoleViewer)
	if err != nil {
		return err
	}
	states, err := shoppingStates(r.URL.Query().Get("state"))
	if err != nil {
		return err
	}
	data, err := a.store.ProjectShopping(r.Context(), a.store.DB(), projectID)
	if err != nil {
		return err
	}
	rank, err := a.store.TodoRanking(r.Context(), a.store.DB(), projectID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, buildShoppingOverview(data, rank, states))
	return nil
}

// shoppingStates reads the comma-separated state filter; empty means every state.
func shoppingStates(raw string) (map[string]bool, error) {
	if raw == "" {
		return map[string]bool{store.ShoppingOpen: true, store.ShoppingOrdered: true, store.ShoppingBought: true}, nil
	}
	states := map[string]bool{}
	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if !store.ValidShoppingState(s) {
			return nil, httpx.BadRequest("state must be a list of open, ordered and bought")
		}
		states[s] = true
	}
	return states, nil
}

// buildShoppingOverview groups the items by task, sums them up and orders the groups
// like the todo view. A parent has its own state and place in the ranking even while the todo view
// shows its subtasks instead. The states filter only what is listed; the sums cover everything.
func buildShoppingOverview(data *store.ProjectShopping, rank *store.TodoRanking, states map[string]bool) shoppingOverview {
	out := shoppingOverview{Currency: data.Currency, Groups: []shoppingGroup{}}
	byTask := map[int64]*shoppingGroup{}
	for _, item := range data.Items {
		task := data.Tasks[item.TaskID]
		if task == nil {
			continue // created between the two queries
		}
		g := byTask[task.ID]
		if g == nil {
			g = &shoppingGroup{Task: task, EffectivePriority: rank.EffectivePriority(task.ID), Next: rank.State(task.ID) == todo.StateNext}
			if task.ParentID != nil {
				g.Parent = data.Tasks[*task.ParentID]
			}
			byTask[task.ID] = g
		}
		var cents int64
		if item.TotalCents != nil {
			cents = *item.TotalCents
		}
		switch item.State {
		case store.ShoppingOpen:
			g.OpenCents += cents
			if task.NotNeeded != nil {
				break // nobody will buy it
			}
			out.Totals.OpenCents += cents
			if g.Next {
				out.Totals.NextCents += cents
			}
			if item.TotalCents == nil {
				out.Totals.OpenUnpricedCount++
			}
		case store.ShoppingOrdered:
			out.Totals.OrderedCents += cents
		case store.ShoppingBought:
			out.Totals.BoughtCents += cents
		}
		if states[item.State] {
			g.Items = append(g.Items, item)
		}
	}
	for _, g := range byTask {
		if len(g.Items) > 0 {
			out.Groups = append(out.Groups, *g)
		}
	}
	slices.SortFunc(out.Groups, func(x, y shoppingGroup) int {
		return cmp.Or(rank.Compare(x.Task.ID, y.Task.ID), cmp.Compare(x.Task.ID, y.Task.ID))
	})
	return out
}
