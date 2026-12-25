package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// The assistant's tables (item 72, migration 0007): conversations with their events and
// proposals, the memory notes and a user's own instructions. Everything
// here is keyed by the user it belongs to: a conversation, a personal note and the instructions
// of another user are ErrNotFound, never an error that says they exist.

// AssistantConversation is a stored conversation. State and Transcript belong to the assistant
// (internal/assistant) and are opaque here.
type AssistantConversation struct {
	ID            string
	UserID        int64
	Title         string
	Lang          string
	ProviderID    string
	ProviderLabel string
	ProviderKind  string
	Model         string
	Seq           int
	Running       bool
	State         json.RawMessage
	Transcript    []byte
	CreatedAt     Time
	UpdatedAt     Time
}

// AssistantEvent is one stored event of a conversation.
type AssistantEvent struct {
	Seq       int
	Type      string
	Data      json.RawMessage
	CreatedAt Time
}

// AssistantProposal is a stored proposal: Data is the card, Plan what applying and undoing need.
type AssistantProposal struct {
	ID    string
	State string
	Data  json.RawMessage
	Plan  json.RawMessage
}

const assistantConversationColumns = `id, user_id, title, lang, provider_id, provider_label, provider_kind, model, seq, running, state, created_at, updated_at`

func scanAssistantConversation(row rowScanner, transcript bool) (*AssistantConversation, error) {
	var c AssistantConversation
	var state string
	dest := []any{&c.ID, &c.UserID, &c.Title, &c.Lang, &c.ProviderID, &c.ProviderLabel, &c.ProviderKind, &c.Model, &c.Seq, &c.Running, &state, &c.CreatedAt, &c.UpdatedAt}
	if transcript {
		dest = append(dest, &c.Transcript)
	}
	if err := row.Scan(dest...); err != nil {
		return nil, notFound(err)
	}
	c.State = json.RawMessage(state)
	if !json.Valid(c.State) {
		c.State = json.RawMessage(`{}`)
	}
	return &c, nil
}

// CreateAssistantConversation stores a new conversation. A user keeps at most keep conversations:
// the ones used longest ago that are not running go; their ids are returned, and the names of the
// files of their attachments, which nothing needs any more.
func (s *Store) CreateAssistantConversation(ctx context.Context, c *AssistantConversation, keep int) (dropped, files []string, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		dropped, files = nil, nil
		rows, err := tx.QueryContext(ctx, `SELECT id FROM assistant_conversations WHERE user_id = ? AND running = 0
			ORDER BY updated_at DESC, created_at DESC, id LIMIT -1 OFFSET ?`, c.UserID, max(keep-1, 0))
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			dropped = append(dropped, id)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, id := range dropped {
			free, err := dropAssistantAttachments(ctx, tx, `conversation_id = ?`, id)
			if err != nil {
				return err
			}
			files = append(files, free...)
			if _, err := tx.ExecContext(ctx, `DELETE FROM assistant_conversations WHERE id = ?`, id); err != nil {
				return err
			}
		}
		state := string(c.State)
		if state == "" {
			state = "{}"
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO assistant_conversations
			(id, user_id, title, lang, provider_id, provider_label, provider_kind, model, seq, running, state, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?)`,
			c.ID, c.UserID, c.Title, c.Lang, c.ProviderID, c.ProviderLabel, c.ProviderKind, c.Model, state, c.CreatedAt, c.UpdatedAt)
		return err
	})
	return dropped, files, err
}

// AssistantConversations lists a user's conversations, the one used last first, without their
// transcripts.
func (s *Store) AssistantConversations(ctx context.Context, q Queryer, userID int64) ([]AssistantConversation, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+assistantConversationColumns+` FROM assistant_conversations
		WHERE user_id = ? ORDER BY updated_at DESC, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AssistantConversation{}
	for rows.Next() {
		c, err := scanAssistantConversation(rows, false)
		if err != nil {
			return nil, err
		}
		list = append(list, *c)
	}
	return list, rows.Err()
}

// AssistantConversation returns a user's conversation with its transcript; ErrNotFound for an
// unknown id and for a conversation of somebody else alike.
func (s *Store) AssistantConversation(ctx context.Context, q Queryer, userID int64, id string) (*AssistantConversation, error) {
	return scanAssistantConversation(q.QueryRowContext(ctx, `SELECT `+assistantConversationColumns+`, transcript
		FROM assistant_conversations WHERE id = ? AND user_id = ?`, id, userID), true)
}

// RenameAssistantConversation gives a user's conversation another title.
func (s *Store) RenameAssistantConversation(ctx context.Context, userID int64, id, title string) error {
	return affected(s.db.ExecContext(ctx, `UPDATE assistant_conversations SET title = ? WHERE id = ? AND user_id = ?`, title, id, userID))
}

// DeleteAssistantConversation removes a user's conversation with its events, proposals and
// attachments, and returns the names of the files nothing needs any more.
func (s *Store) DeleteAssistantConversation(ctx context.Context, userID int64, id string) (files []string, err error) {
	err = s.Tx(ctx, func(tx *Tx) error {
		// the user in the condition: nothing of somebody else's conversation is touched
		files, err = dropAssistantAttachments(ctx, tx, `conversation_id = ? AND user_id = ?`, id, userID)
		if err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, `DELETE FROM assistant_conversations WHERE id = ? AND user_id = ?`, id, userID))
	})
	return files, err
}

// affected turns "no row changed" into ErrNotFound.
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AssistantSave is what one write of a conversation carries: its new events, changed proposals
// and the row as it is now. A nil Transcript keeps the stored one.
type AssistantSave struct {
	ID         string
	Title      string
	Lang       string
	Seq        int
	Running    bool
	State      json.RawMessage
	Transcript []byte
	Events     []AssistantEvent
	Proposals  []AssistantProposal
	UpdatedAt  Time
	// The provider the conversation talks to now, when ProviderKind is set.
	ProviderID, ProviderLabel, ProviderKind, Model string
}

// SaveAssistantConversation writes a conversation's new events, changed proposals and its row in
// one transaction. ErrNotFound when the conversation was deleted meanwhile.
func (s *Store) SaveAssistantConversation(ctx context.Context, in *AssistantSave) error {
	return s.Tx(ctx, func(tx *Tx) error {
		state := string(in.State)
		if state == "" {
			state = "{}"
		}
		query := `UPDATE assistant_conversations SET title = ?, lang = ?, seq = ?, running = ?, state = ?, updated_at = ?`
		args := []any{in.Title, in.Lang, in.Seq, in.Running, state, in.UpdatedAt}
		if in.Transcript != nil {
			query += `, transcript = ?`
			args = append(args, in.Transcript)
		}
		if in.ProviderKind != "" {
			query += `, provider_id = ?, provider_label = ?, provider_kind = ?, model = ?`
			args = append(args, in.ProviderID, in.ProviderLabel, in.ProviderKind, in.Model)
		}
		if err := affected(tx.ExecContext(ctx, query+` WHERE id = ?`, append(args, in.ID)...)); err != nil {
			return err
		}
		for _, e := range in.Events {
			data := string(e.Data)
			if data == "" {
				data = "{}"
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO assistant_events (conversation_id, seq, type, data, created_at)
				VALUES (?, ?, ?, ?, ?)`, in.ID, e.Seq, e.Type, data, e.CreatedAt); err != nil {
				return err
			}
		}
		for _, p := range in.Proposals {
			plan := string(p.Plan)
			if plan == "" {
				plan = "{}"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO assistant_proposals (conversation_id, id, state, data, plan, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT (conversation_id, id) DO UPDATE SET state = excluded.state, data = excluded.data,
					plan = excluded.plan, updated_at = excluded.updated_at`,
				in.ID, p.ID, p.State, string(p.Data), plan, in.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

// AssistantEvents returns a conversation's events after seq, in order.
func (s *Store) AssistantEvents(ctx context.Context, q Queryer, conversationID string, after int) ([]AssistantEvent, error) {
	rows, err := q.QueryContext(ctx, `SELECT seq, type, data, created_at FROM assistant_events
		WHERE conversation_id = ? AND seq > ? ORDER BY seq`, conversationID, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []AssistantEvent
	for rows.Next() {
		var e AssistantEvent
		var data string
		if err := rows.Scan(&e.Seq, &e.Type, &data, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Data = json.RawMessage(data)
		list = append(list, e)
	}
	return list, rows.Err()
}

// AssistantProposals returns a conversation's proposals in the order they were made.
func (s *Store) AssistantProposals(ctx context.Context, q Queryer, conversationID string) ([]AssistantProposal, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, state, data, plan FROM assistant_proposals
		WHERE conversation_id = ? ORDER BY length(id), id`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []AssistantProposal
	for rows.Next() {
		var p AssistantProposal
		var data, plan string
		if err := rows.Scan(&p.ID, &p.State, &data, &plan); err != nil {
			return nil, err
		}
		p.Data, p.Plan = json.RawMessage(data), json.RawMessage(plan)
		list = append(list, p)
	}
	return list, rows.Err()
}

// InterruptedAssistantConversations returns the conversations whose turn was running when the
// server stopped.
func (s *Store) InterruptedAssistantConversations(ctx context.Context, q Queryer) ([]AssistantConversation, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+assistantConversationColumns+` FROM assistant_conversations WHERE running = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []AssistantConversation
	for rows.Next() {
		c, err := scanAssistantConversation(rows, false)
		if err != nil {
			return nil, err
		}
		list = append(list, *c)
	}
	return list, rows.Err()
}

// The scopes of a memory note, and who wrote one.
const (
	NotePersonal    = "personal"
	NoteShared      = "shared"
	NoteByAssistant = "assistant"
	NoteByPerson    = "person"
)

// AssistantNote is a memory note. A personal one belongs to UserID; a shared one is everybody's
// and names its author.
type AssistantNote struct {
	ID         int64  `json:"id"`
	Scope      string `json:"scope"`
	UserID     *int64 `json:"-"`
	AuthorID   *int64 `json:"-"`
	AuthorName string `json:"author,omitempty"` // shared notes: who wrote or last edited it
	Text       string `json:"text"`
	By         string `json:"by"`
	AfterData  bool   `json:"after_data,omitempty"`
	CreatedAt  Time   `json:"created_at"`
	UpdatedAt  Time   `json:"updated_at"`
}

// ErrAssistantNoteExists and ErrAssistantNotesFull refuse a note.
var (
	ErrAssistantNoteExists = errors.New("the note is kept already")
	ErrAssistantNotesFull  = errors.New("no more notes can be kept")
)

const assistantNoteColumns = `n.id, n.scope, n.user_id, n.author_id, coalesce(u.name, ''), n.content, n.by, n.after_data, n.created_at, n.updated_at`

func scanAssistantNote(row rowScanner) (*AssistantNote, error) {
	var n AssistantNote
	if err := row.Scan(&n.ID, &n.Scope, &n.UserID, &n.AuthorID, &n.AuthorName, &n.Text, &n.By, &n.AfterData, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	if n.Scope == NotePersonal {
		n.AuthorName = ""
	}
	return &n, nil
}

// noteVisible is the condition "the note is this user's or shared".
const noteVisible = `((n.scope = 'personal' AND n.user_id = ?) OR n.scope = 'shared')`

// AssistantNotes returns the notes of one scope a user sees, oldest first: their own personal
// ones, or the shared ones.
func (s *Store) AssistantNotes(ctx context.Context, q Queryer, userID int64, scope string) ([]AssistantNote, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+assistantNoteColumns+` FROM assistant_notes n LEFT JOIN users u ON u.id = n.author_id
		WHERE n.scope = ? AND `+noteVisible+` ORDER BY n.id`, scope, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AssistantNote{}
	for rows.Next() {
		n, err := scanAssistantNote(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *n)
	}
	return list, rows.Err()
}

// AssistantNote returns a note the user sees, or ErrNotFound (also for another user's personal one).
func (s *Store) AssistantNote(ctx context.Context, q Queryer, userID, id int64) (*AssistantNote, error) {
	return scanAssistantNote(q.QueryRowContext(ctx, `SELECT `+assistantNoteColumns+` FROM assistant_notes n LEFT JOIN users u ON u.id = n.author_id
		WHERE n.id = ? AND `+noteVisible, id, userID))
}

// AddAssistantNote keeps a note for the user (personal) or for everybody (shared). At most limit
// notes per scope (and owner); the same text, whatever its case, is not kept twice. keepID > 0
// puts a forgotten note back under its old id (an undo).
func (s *Store) AddAssistantNote(ctx context.Context, userID int64, scope, text, by string, afterData bool, limit int, keepID int64) (*AssistantNote, error) {
	var note *AssistantNote
	err := s.Tx(ctx, func(tx *Tx) error {
		owner := any(nil)
		where, args := `scope = 'shared'`, []any{}
		if scope == NotePersonal {
			owner = userID
			where, args = `scope = 'personal' AND user_id = ?`, []any{userID}
		}
		var count int
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(max(lower(content) = lower(?)), 0) FROM assistant_notes WHERE `+where,
			append([]any{text}, args...)...).Scan(&count, &exists); err != nil {
			return err
		}
		if exists {
			return ErrAssistantNoteExists
		}
		if count >= limit {
			return ErrAssistantNotesFull
		}
		now := Now()
		var id any
		if keepID > 0 {
			id = keepID
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO assistant_notes (id, scope, user_id, author_id, content, by, after_data, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, scope, owner, userID, text, by, afterData, now, now)
		if err != nil {
			if IsUniqueViolation(err) {
				return ErrAssistantNoteExists
			}
			return err
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		note, err = s.AssistantNote(ctx, tx, userID, newID)
		return err
	})
	return note, err
}

// EditAssistantNote changes the text of a note the user sees; the note becomes a person's, and a
// shared one names the user as its author.
func (s *Store) EditAssistantNote(ctx context.Context, userID, id int64, text string) (*AssistantNote, error) {
	var note *AssistantNote
	err := s.Tx(ctx, func(tx *Tx) error {
		old, err := s.AssistantNote(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM assistant_notes WHERE id <> ? AND scope = ?
			AND user_id IS ? AND lower(content) = lower(?))`, id, old.Scope, old.UserID, text).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrAssistantNoteExists
		}
		if _, err := tx.ExecContext(ctx, `UPDATE assistant_notes SET content = ?, by = 'person', after_data = 0, author_id = ?, updated_at = ?
			WHERE id = ?`, text, userID, Now(), id); err != nil {
			return err
		}
		note, err = s.AssistantNote(ctx, tx, userID, id)
		return err
	})
	return note, err
}

// DeleteAssistantNote forgets a note the user sees and returns it as it was.
func (s *Store) DeleteAssistantNote(ctx context.Context, userID, id int64) (*AssistantNote, error) {
	var note *AssistantNote
	err := s.Tx(ctx, func(tx *Tx) error {
		var err error
		if note, err = s.AssistantNote(ctx, tx, userID, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM assistant_notes WHERE id = ?`, id)
		return err
	})
	return note, err
}

// ClearAssistantNotes forgets every note of a scope: the user's personal ones, or the shared ones.
func (s *Store) ClearAssistantNotes(ctx context.Context, userID int64, scope string) error {
	if scope == NoteShared {
		_, err := s.db.ExecContext(ctx, `DELETE FROM assistant_notes WHERE scope = 'shared'`)
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM assistant_notes WHERE scope = 'personal' AND user_id = ?`, userID)
	return err
}

// AssistantUserSettings is what a user set for the assistant themselves.
type AssistantUserSettings struct {
	Instructions string `json:"instructions"`
	// Notes: the assistant may keep personal notes and reads them.
	Notes bool `json:"notes"`
}

// AssistantUserSettings returns a user's settings; the defaults when none are stored.
func (s *Store) AssistantUserSettings(ctx context.Context, q Queryer, userID int64) (AssistantUserSettings, error) {
	out := AssistantUserSettings{Notes: true}
	err := q.QueryRowContext(ctx, `SELECT instructions, keep_notes FROM assistant_user_settings WHERE user_id = ?`, userID).Scan(&out.Instructions, &out.Notes)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return out, err
}

// SetAssistantUserSettings stores a user's settings.
func (s *Store) SetAssistantUserSettings(ctx context.Context, userID int64, in AssistantUserSettings) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO assistant_user_settings (user_id, instructions, keep_notes, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET instructions = excluded.instructions, keep_notes = excluded.keep_notes, updated_at = excluded.updated_at`,
		userID, strings.TrimSpace(in.Instructions), in.Notes, Now())
	return err
}

// DependencyProblem says why "task is blocked by blocker" could not be added, without adding it:
// ErrTaskDependencyCycle for a cycle (also a task waiting for itself), nil when it could. exists
// says the dependency is there already. It asks what AddTaskDependency asks before it writes.
func (s *Store) DependencyProblem(ctx context.Context, q Queryer, taskID, blockerID int64) (exists bool, err error) {
	if taskID == blockerID {
		return false, ErrTaskDependencyCycle
	}
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_dependencies WHERE task_id = ? AND blocked_by_id = ?)`,
		taskID, blockerID).Scan(&exists); err != nil || exists {
		return exists, err
	}
	var cycle bool
	if err := q.QueryRowContext(ctx, `
		WITH RECURSIVE waits_for(id) AS (
			SELECT ?
			UNION
			SELECT d.blocked_by_id FROM task_dependencies d JOIN waits_for w ON d.task_id = w.id
		)
		SELECT EXISTS (SELECT 1 FROM waits_for WHERE id = ?)`, blockerID, taskID).Scan(&cycle); err != nil {
		return false, err
	}
	if cycle {
		return false, ErrTaskDependencyCycle
	}
	return false, nil
}

type viaAssistantKey struct{}

// ViaAssistant marks a request as a person applying (or undoing) a proposal of the assistant:
// the activity rows it writes carry "via": "assistant" in their data, so the log can say
// "(proposed by the assistant)". The actor stays the person.
func ViaAssistant(ctx context.Context) context.Context {
	return context.WithValue(ctx, viaAssistantKey{}, true)
}

// IsViaAssistant reports whether ctx was marked with ViaAssistant.
func IsViaAssistant(ctx context.Context) bool {
	on, _ := ctx.Value(viaAssistantKey{}).(bool)
	return on
}

// markViaAssistant adds "via": "assistant" to an activity's data object.
func markViaAssistant(raw []byte) []byte {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return raw
	}
	m["via"] = json.RawMessage(`"assistant"`)
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}
