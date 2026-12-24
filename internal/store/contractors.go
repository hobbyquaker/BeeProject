package store

import (
	"context"
	"strings"
)

// Contractor is anyone hired or booked: a tradesperson, a caterer, a venue (docs/api.md,
// Objects). Contractors belong to the instance, not to a project.
type Contractor struct {
	ID int64 `json:"id"`
	ContractorFields
	CreatedAt Time `json:"created_at"`
}

// ContractorFields are the fields of a contractor that a client sets.
type ContractorFields struct {
	Name          string  `json:"name"`
	Trade         *string `json:"trade"`
	ContactPerson *string `json:"contact_person"`
	Phone         *string `json:"phone"`
	Email         *string `json:"email"`
	Website       *string `json:"website"`
	Address       *string `json:"address"`
	Note          *string `json:"note"`
}

func (f *ContractorFields) equal(o *ContractorFields) bool {
	return f.Name == o.Name && equalPtr(f.Trade, o.Trade) && equalPtr(f.ContactPerson, o.ContactPerson) &&
		equalPtr(f.Phone, o.Phone) && equalPtr(f.Email, o.Email) && equalPtr(f.Website, o.Website) &&
		equalPtr(f.Address, o.Address) && equalPtr(f.Note, o.Note)
}

// matches reports whether every one of the lower-case words occurs somewhere in the contractor.
func (f *ContractorFields) matches(words []string) bool {
	var all strings.Builder
	all.WriteString(f.Name)
	for _, s := range []*string{f.Trade, f.ContactPerson, f.Phone, f.Email, f.Website, f.Address, f.Note} {
		if s != nil {
			all.WriteString("\n" + *s)
		}
	}
	text := strings.ToLower(all.String())
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func (s *Store) contractors(ctx context.Context, q Queryer, tail string, args ...any) ([]Contractor, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, name, trade, contact_person, phone, email, website, address, note, created_at
		FROM contractors `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Contractor{}
	for rows.Next() {
		var c Contractor
		if err := rows.Scan(&c.ID, &c.Name, &c.Trade, &c.ContactPerson, &c.Phone, &c.Email, &c.Website, &c.Address, &c.Note,
			&c.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// Contractors returns the address book by name, narrowed to the contractors in which every
// word of query occurs. The search runs here and not in SQL, as SQLite ignores the case of
// ASCII letters only ("müller" must find "MÜLLER").
func (s *Store) Contractors(ctx context.Context, q Queryer, query string) ([]Contractor, error) {
	all, err := s.contractors(ctx, q, `ORDER BY name COLLATE NOCASE, id`)
	words := strings.Fields(strings.ToLower(query))
	if err != nil || len(words) == 0 {
		return all, err
	}
	found := []Contractor{}
	for _, c := range all {
		if c.matches(words) {
			found = append(found, c)
		}
	}
	return found, nil
}

// Contractor returns one contractor, or ErrNotFound.
func (s *Store) Contractor(ctx context.Context, q Queryer, id int64) (*Contractor, error) {
	list, err := s.contractors(ctx, q, `WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// CreateContractor adds a contractor to the address book.
func (s *Store) CreateContractor(ctx context.Context, actorID int64, f ContractorFields) (*Contractor, error) {
	now := Now()
	c := &Contractor{ContractorFields: f, CreatedAt: now}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO contractors (name, trade, contact_person, phone, email, website, address, note, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		f.Name, f.Trade, f.ContactPerson, f.Phone, f.Email, f.Website, f.Address, f.Note, actorID, now, now).Scan(&c.ID)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// UpdateContractor lets change edit the current fields in the transaction and saves the result.
// An error of change aborts and is returned. As commissions carry their contractor,
// task.detail_changed goes out for every task that has one with this contractor, and task.updated
// with a new name, which is part of the summary.
func (s *Store) UpdateContractor(ctx context.Context, actorID, id int64, change func(*ContractorFields) error) (*Contractor, error) {
	var c *Contractor
	err := s.Tx(ctx, func(tx *Tx) error {
		var err error
		if c, err = s.Contractor(ctx, tx, id); err != nil {
			return err
		}
		f := c.ContractorFields
		if err := change(&f); err != nil {
			return err
		}
		if f.equal(&c.ContractorFields) {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE contractors SET name = ?, trade = ?, contact_person = ?, phone = ?, email = ?, website = ?, address = ?,
			       note = ?, updated_at = ? WHERE id = ?`,
			f.Name, f.Trade, f.ContactPerson, f.Phone, f.Email, f.Website, f.Address, f.Note, Now(), id); err != nil {
			return err
		}
		renamed := f.Name != c.Name
		c.ContractorFields = f
		tasks, err := queryIDs(ctx, tx, `SELECT DISTINCT task_id FROM commissions WHERE contractor_id = ? ORDER BY task_id`, id)
		if err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.publishDetailChanged(ctx, actorID, tasks)
			if renamed {
				s.PublishTaskUpdated(ctx, actorID, tasks...)
			}
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// DeleteContractor removes a contractor. While commissions use it, that fails with a foreign
// key violation (IsForeignKeyViolation).
func (s *Store) DeleteContractor(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM contractors WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrNotFound
}
