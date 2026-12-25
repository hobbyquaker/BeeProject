package store

import (
	"context"
	"net/url"
	"strings"
)

// The states of a shopping item.
const (
	ShoppingOpen    = "open"
	ShoppingOrdered = "ordered"
	ShoppingBought  = "bought"
)

// ValidShoppingState reports whether s is a state of a shopping item.
func ValidShoppingState(s string) bool {
	return s == ShoppingOpen || s == ShoppingOrdered || s == ShoppingBought
}

// ShoppingItem is something to buy for a task (docs/api.md, Objects).
type ShoppingItem struct {
	ID             int64   `json:"id"`
	TaskID         int64   `json:"task_id"`
	Name           string  `json:"name"`
	URL            *string `json:"url"`
	Vendor         *string `json:"vendor"` // the explicit one, else derived from the URL
	Quantity       int64   `json:"quantity"`
	UnitPriceCents *int64  `json:"unit_price_cents"`
	TotalCents     *int64  `json:"total_cents"`
	State          string  `json:"state"`
	Note           *string `json:"note"`
	Position       float64 `json:"position"`
	CreatedBy      *User   `json:"created_by"`
	CreatedAt      Time    `json:"created_at"`
	UpdatedAt      Time    `json:"updated_at"`
	BoughtAt       *Time   `json:"bought_at"`

	// explicitVendor is the vendor column: NULL while the vendor follows the URL.
	explicitVendor *string
}

// ShoppingFields are the fields of an item that a client sets. Vendor is the explicit vendor;
// nil means "derive it from the URL".
type ShoppingFields struct {
	Name           string
	URL            *string
	Vendor         *string
	Quantity       int64
	UnitPriceCents *int64
	State          string
	Note           *string
}

func (i *ShoppingItem) fields() ShoppingFields {
	return ShoppingFields{Name: i.Name, URL: i.URL, Vendor: i.explicitVendor, Quantity: i.Quantity,
		UnitPriceCents: i.UnitPriceCents, State: i.State, Note: i.Note}
}

// normalize drops an explicit vendor that says the same as the URL, so it follows the URL when
// that changes later.
func (f *ShoppingFields) normalize() {
	if derived := VendorFromURL(f.URL); f.Vendor != nil && derived != nil && strings.EqualFold(*f.Vendor, *derived) {
		f.Vendor = nil
	}
}

func (f *ShoppingFields) effectiveVendor() *string {
	if f.Vendor != nil {
		return f.Vendor
	}
	return VendorFromURL(f.URL)
}

// VendorFromURL returns the host of the URL in lower case without a leading "www.", or nil.
func VendorFromURL(raw *string) *string {
	if raw == nil {
		return nil
	}
	u, err := url.Parse(*raw)
	if err != nil {
		return nil
	}
	host := strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), "www.")
	if host == "" {
		return nil
	}
	return &host
}

// shoppingItems is the one query shape for ShoppingItem. The tail may use the aliases i
// (shopping_items), t (its task) and u (the creator).
func (s *Store) shoppingItems(ctx context.Context, q Queryer, tail string, args ...any) ([]ShoppingItem, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT i.id, i.task_id, i.name, i.url, i.vendor, i.quantity, i.unit_price_cents, i.state, i.note, i.position,
		       u.id, u.name, u.email, u.avatar_url, i.created_at, i.updated_at, i.bought_at
		FROM shopping_items i
		JOIN tasks t ON t.id = i.task_id
		JOIN users u ON u.id = i.created_by
		`+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ShoppingItem{}
	for rows.Next() {
		var (
			i ShoppingItem
			u User
		)
		if err := rows.Scan(&i.ID, &i.TaskID, &i.Name, &i.URL, &i.explicitVendor, &i.Quantity, &i.UnitPriceCents, &i.State,
			&i.Note, &i.Position, &u.ID, &u.Name, &u.Email, &u.AvatarURL, &i.CreatedAt, &i.UpdatedAt, &i.BoughtAt); err != nil {
			return nil, err
		}
		i.CreatedBy = &u
		f := i.fields()
		i.Vendor = f.effectiveVendor()
		if i.UnitPriceCents != nil {
			total := i.Quantity * *i.UnitPriceCents // bounded by the API's limits
			i.TotalCents = &total
		}
		list = append(list, i)
	}
	return list, rows.Err()
}

// ShoppingItem returns one item, or ErrNotFound.
func (s *Store) ShoppingItem(ctx context.Context, q Queryer, id int64) (*ShoppingItem, error) {
	list, err := s.shoppingItems(ctx, q, `WHERE i.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// TaskShoppingItems returns the items of a task by position.
func (s *Store) TaskShoppingItems(ctx context.Context, q Queryer, taskID int64) ([]ShoppingItem, error) {
	return s.shoppingItems(ctx, q, `WHERE i.task_id = ? ORDER BY i.position, i.id`, taskID)
}

// CreateShoppingItem appends an item to the task's list, with its activity row and events.
func (s *Store) CreateShoppingItem(ctx context.Context, actorID, taskID int64, f ShoppingFields) (*ShoppingItem, error) {
	f.normalize()
	var item *ShoppingItem
	err := s.Tx(ctx, func(tx *Tx) error {
		projectID, err := s.TaskProjectID(ctx, tx, taskID)
		if err != nil {
			return err
		}
		now := Now()
		var boughtAt *Time
		if f.State == ShoppingBought {
			boughtAt = &now
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO shopping_items (id, task_id, name, url, vendor, quantity, unit_price_cents, state, note, position,
			                            created_by, created_at, updated_at, bought_at)
			VALUES (`+newID("shopping_items")+`, ?, ?, ?, ?, ?, ?, ?, ?,
			        (SELECT coalesce(max(position), 0) + 1024 FROM shopping_items WHERE task_id = ?), ?, ?, ?, ?)
			RETURNING id`,
			taskID, f.Name, f.URL, f.Vendor, f.Quantity, f.UnitPriceCents, f.State, f.Note, taskID,
			actorID, now, now, boughtAt).Scan(&id); err != nil {
			return err
		}
		if err := s.AddActivity(ctx, tx, taskID, actorID, ActShoppingItemAdded, map[string]any{"name": f.Name}); err != nil {
			return err
		}
		s.shoppingChanged(ctx, tx, projectID, actorID, taskID)
		item, err = s.ShoppingItem(ctx, tx, id)
		return err
	})
	return item, err
}

// UpdateShoppingItem lets change edit the item's current fields in the transaction and saves
// the result. An error of change aborts and is returned. If nothing changed, nothing is
// written, logged or published.
func (s *Store) UpdateShoppingItem(ctx context.Context, actorID, id int64, change func(*ShoppingFields) error) (*ShoppingItem, error) {
	var item *ShoppingItem
	err := s.Tx(ctx, func(tx *Tx) error {
		var err error
		if item, err = s.ShoppingItem(ctx, tx, id); err != nil {
			return err
		}
		before := item.fields()
		after := before
		if err := change(&after); err != nil {
			return err
		}
		after.normalize()
		changes := shoppingChanges(before, after)
		if len(changes) == 0 {
			return nil
		}
		projectID, err := s.TaskProjectID(ctx, tx, item.TaskID)
		if err != nil {
			return err
		}
		now := Now()
		boughtAt := item.BoughtAt
		if after.State != ShoppingBought {
			boughtAt = nil
		} else if before.State != ShoppingBought {
			boughtAt = &now
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE shopping_items SET name = ?, url = ?, vendor = ?, quantity = ?, unit_price_cents = ?, state = ?, note = ?,
			       bought_at = ?, updated_at = ? WHERE id = ?`,
			after.Name, after.URL, after.Vendor, after.Quantity, after.UnitPriceCents, after.State, after.Note,
			boughtAt, now, id); err != nil {
			return err
		}
		if err := s.AddActivity(ctx, tx, item.TaskID, actorID, ActShoppingItemChanged,
			map[string]any{"name": after.Name, "changes": changes}); err != nil {
			return err
		}
		s.shoppingChanged(ctx, tx, projectID, actorID, item.TaskID)
		item, err = s.ShoppingItem(ctx, tx, id)
		return err
	})
	return item, err
}

func shoppingChanges(a, b ShoppingFields) []fieldChange {
	var out []fieldChange
	add := func(changed bool, field string, from, to any) {
		if changed {
			out = append(out, fieldChange{field, Change{from, to}})
		}
	}
	add(a.Name != b.Name, "name", a.Name, b.Name)
	add(a.State != b.State, "state", a.State, b.State)
	add(a.Quantity != b.Quantity, "quantity", a.Quantity, b.Quantity)
	add(!equalPtr(a.UnitPriceCents, b.UnitPriceCents), "unit_price_cents", a.UnitPriceCents, b.UnitPriceCents)
	add(!equalPtr(a.URL, b.URL), "url", a.URL, b.URL)
	add(!equalPtr(a.Vendor, b.Vendor), "vendor", a.effectiveVendor(), b.effectiveVendor())
	add(!equalPtr(a.Note, b.Note), "note", nil, nil) // the text is too long for the log
	return out
}

// MoveShoppingItem places the item before another one of the same task, or at the end of the
// list for nil. ok is false if beforeID is not an item of that task. Reordering is not logged
// as activity.
func (s *Store) MoveShoppingItem(ctx context.Context, actorID, id int64, beforeID *int64) (item *ShoppingItem, ok bool, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		var err error
		if item, err = s.ShoppingItem(ctx, tx, id); err != nil {
			return err
		}
		current, err := queryIDs(ctx, tx, `SELECT id FROM shopping_items WHERE task_id = ? ORDER BY position, id`, item.TaskID)
		if err != nil {
			return err
		}
		if beforeID != nil && *beforeID == id {
			ok = true // before itself: stays where it is
			return nil
		}
		order := make([]int64, 0, len(current))
		for _, other := range current {
			if beforeID != nil && other == *beforeID {
				order = append(order, id)
				ok = true
			}
			if other != id {
				order = append(order, other)
			}
		}
		if beforeID == nil {
			order = append(order, id)
			ok = true
		}
		if !ok {
			return nil
		}
		projectID, err := s.TaskProjectID(ctx, tx, item.TaskID)
		if err != nil {
			return err
		}
		// A task's list is short, so it is simply renumbered: gaps never run out.
		for n, other := range order {
			if _, err := tx.ExecContext(ctx, `UPDATE shopping_items SET position = ? WHERE id = ?`, float64(n+1)*1024, other); err != nil {
				return err
			}
		}
		s.shoppingChanged(ctx, tx, projectID, actorID, item.TaskID)
		item, err = s.ShoppingItem(ctx, tx, id)
		return err
	})
	return item, ok, err
}

// DeleteShoppingItem removes an item, with its activity row and events.
func (s *Store) DeleteShoppingItem(ctx context.Context, actorID, id int64) error {
	return s.Tx(ctx, func(tx *Tx) error {
		item, err := s.ShoppingItem(ctx, tx, id)
		if err != nil {
			return err
		}
		projectID, err := s.TaskProjectID(ctx, tx, item.TaskID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shopping_items WHERE id = ?`, id); err != nil {
			return err
		}
		if err := s.AddActivity(ctx, tx, item.TaskID, actorID, ActShoppingItemRemoved, map[string]any{"name": item.Name}); err != nil {
			return err
		}
		s.shoppingChanged(ctx, tx, projectID, actorID, item.TaskID)
		return nil
	})
}

// shoppingChanged publishes the events of a change to a task's shopping list after the commit.
func (s *Store) shoppingChanged(ctx context.Context, tx *Tx, projectID, actorID, taskID int64) {
	tx.AfterCommit(func() {
		s.PublishTaskDetailChanged(projectID, actorID, taskID)
		s.PublishTaskUpdated(ctx, actorID, taskID)
	})
}

// ProjectShopping is the raw material of the shopping overview.
type ProjectShopping struct {
	Currency string
	Items    []ShoppingItem         // all items of the project, by task and position
	Tasks    map[int64]*TaskSummary // the tasks with items, and their parents
}

// ProjectShopping loads all shopping items of a project with their tasks and those' parents.
func (s *Store) ProjectShopping(ctx context.Context, q Queryer, projectID int64) (*ProjectShopping, error) {
	out := &ProjectShopping{Tasks: map[int64]*TaskSummary{}}
	if err := q.QueryRowContext(ctx, `SELECT currency FROM projects WHERE id = ?`, projectID).Scan(&out.Currency); err != nil {
		return nil, notFound(err)
	}
	var err error
	if out.Items, err = s.shoppingItems(ctx, q, `WHERE t.project_id = ? ORDER BY i.task_id, i.position, i.id`, projectID); err != nil {
		return nil, err
	}
	tasks, err := s.TaskSummaries(ctx, q, `
		WHERE t.project_id = ? AND (
		      EXISTS (SELECT 1 FROM shopping_items i WHERE i.task_id = t.id)
		   OR EXISTS (SELECT 1 FROM tasks c JOIN shopping_items i ON i.task_id = c.id WHERE c.parent_id = t.id))`, projectID)
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		out.Tasks[tasks[i].ID] = &tasks[i]
	}
	return out, nil
}
