package store

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/checklist"
)

// TaskSummary is the task as lists, the board, the todo view, the graph, events and references
// carry it (docs/api.md, Objects). There is exactly one query that builds it: TaskSummaries.
//
// Note for types that embed it (the Task detail object): TaskSummary has its own MarshalJSON,
// and an embedded method is promoted, so the outer struct must define MarshalJSON itself or
// only the summary's fields are sent.
type TaskSummary struct {
	ID             int64    `json:"id"`
	Ref            string   `json:"ref"`
	ProjectID      int64    `json:"project_id"`
	Number         int64    `json:"number"`
	ParentID       *int64   `json:"parent_id"`
	Title          string   `json:"title"`
	StatusID       int64    `json:"status_id"`
	StatusCategory string   `json:"status_category"`
	Priority       Priority `json:"priority"`
	Assignees      []User   `json:"assignees"` // in the order they were assigned; never nil
	LabelIDs       []int64  `json:"label_ids"` // its own
	// InheritedLabelIDs are the labels of the task a subtask belongs to, which hold for it too; they may
	// be among its own as well. Read, never stored. Never nil.
	InheritedLabelIDs []int64 `json:"inherited_label_ids"`
	PlannedStartDate  *string `json:"planned_start_date"`
	DueDate           *string `json:"due_date"`
	StartedAt         *Time   `json:"started_at"`
	Repeat            *string `json:"repeat"` // the interval (repeat.go), nil: never
	Position          float64 `json:"position"`

	// Derived fields.
	SubtaskCount        int     `json:"subtask_count"` // without those that are not needed
	SubtaskDoneCount    int     `json:"subtask_done_count"`
	SubtaskIdleCount    int     `json:"subtask_not_needed_count"` // those
	ChecklistCount      int     `json:"checklist_count"`          // tick boxes in the description
	ChecklistDoneCount  int     `json:"checklist_done_count"`     // the ticked ones
	Blocked             bool    `json:"blocked"`                  // waits for a task or a decision of its own
	OpenBlockerIDs      []int64 `json:"open_blocker_ids"`         // the blockers that are not done and needed, by id; never nil
	BlockedByCount      int     `json:"blocked_by_count"`
	BlocksCount         int     `json:"blocks_count"`
	CommentCount        int     `json:"comment_count"`
	AttachmentCount     int     `json:"attachment_count"`
	OpenDecisionCount   int     `json:"open_decision_count"`
	CommissionOpenCount int     `json:"commission_open_count"`
	ShoppingOpenCount   int     `json:"shopping_open_count"`
	ShoppingOpenCents   int64   `json:"shopping_open_cents"`

	// WaitingDecisions are the open decisions the task depends on, as a whole or on an option; never nil.
	WaitingDecisions []DecisionRef `json:"waiting_decisions"`
	// NotNeeded says why the task is not needed: another option was chosen than the one it, or the
	// task it belongs to, depends on. nil: it is needed, or done. It then waits for nothing.
	NotNeeded *NotNeeded `json:"not_needed"`

	// RepeatNext is the task that was made when this one was done, nil if there is none.
	RepeatNext *RepeatNext `json:"repeat_next"`

	// Commissioned is the commission somebody is on or will come for, nil if there is none.
	Commissioned *CommissionedSummary `json:"commissioned"`

	CreatedAt   Time  `json:"created_at"`
	UpdatedAt   Time  `json:"updated_at"`
	CompletedAt *Time `json:"completed_at"`

	// Restricted marks a task in a project the reader is not a member of. It is then sent as
	// {"id", "ref", "restricted": true} only. Set by RestrictTaskSummaries.
	Restricted bool `json:"-"`
}

// CommissionedSummary is what a TaskSummary tells about a commission in state commissioned.
type CommissionedSummary struct {
	Title                string  `json:"title"`
	Contractor           *string `json:"contractor"` // the name
	AppointmentStart     *string `json:"appointment_start"`
	AppointmentEnd       *string `json:"appointment_end"`
	AppointmentStartTime *string `json:"appointment_start_time"`
	AppointmentEndTime   *string `json:"appointment_end_time"`
}

// MarshalJSON sends the restricted form for tasks the reader may not see.
func (t TaskSummary) MarshalJSON() ([]byte, error) {
	if t.Restricted {
		return json.Marshal(struct {
			ID         int64  `json:"id"`
			Ref        string `json:"ref"`
			Restricted bool   `json:"restricted"`
		}{t.ID, t.Ref, true})
	}
	type plain TaskSummary // drops the method, keeps the tags
	return json.Marshal(plain(t))
}

// IsDone reports whether the task is in a status of category done.
func (t *TaskSummary) IsDone() bool { return t.StatusCategory == CategoryDone }

// taskSummarySelect is the one query shape behind every TaskSummary. The aliases t (tasks),
// p (projects) and s (statuses) are available to the tail the callers append. The description
// comes along only where it may have tick boxes, which are counted here and not stored.
const taskSummarySelect = `
SELECT t.id, p.key, t.project_id, t.number, t.parent_id, t.title, t.status_id, s.category, t.priority,
       (SELECT json_group_array(json_object('id', u.id, 'name', u.name, 'email', u.email, 'avatar_url', u.avatar_url)
                                ORDER BY ta.position, ta.user_id)
          FROM task_assignees ta JOIN users u ON u.id = ta.user_id WHERE ta.task_id = t.id),
       (SELECT group_concat(label_id) FROM (SELECT label_id FROM task_labels WHERE task_id = t.id ORDER BY label_id)),
       (SELECT group_concat(label_id) FROM (SELECT label_id FROM task_labels WHERE task_id = t.parent_id ORDER BY label_id)),
       t.planned_start_date, t.due_date, t.started_at, t.repeat_every, t.position,
       (SELECT json_object('id', n.id, 'ref', p.key || '-' || n.number, 'planned_start_date', n.planned_start_date, 'due_date', n.due_date)
          FROM tasks n WHERE n.repeat_of = t.id ORDER BY n.id DESC LIMIT 1),
       (SELECT count(*) FROM tasks c JOIN statuses cs ON cs.id = c.status_id
         WHERE c.parent_id = t.id AND ` + countedSubtaskSQL + `),
       (SELECT count(*) FROM tasks c JOIN statuses cs ON cs.id = c.status_id
         WHERE c.parent_id = t.id AND cs.category = 'done'),
       (SELECT count(*) FROM tasks c JOIN statuses cs ON cs.id = c.status_id
         WHERE c.parent_id = t.id AND NOT ` + countedSubtaskSQL + `),
       CASE WHEN t.description LIKE '%[ ]%' OR t.description LIKE '%[x]%' THEN t.description END,
       (SELECT group_concat(id) FROM (SELECT b.id FROM task_dependencies d JOIN tasks b ON b.id = d.blocked_by_id
          JOIN statuses bs ON bs.id = b.status_id WHERE d.task_id = t.id AND bs.category <> 'done'
           AND b.id NOT IN ` + notNeededSQL + ` ORDER BY b.id)),
       s.category <> 'done' AND t.id IN ` + notNeededSQL + `,` + waitingDecisionsSQL + `,
       (SELECT count(*) FROM task_dependencies d WHERE d.task_id = t.id),
       (SELECT count(*) FROM task_dependencies d WHERE d.blocked_by_id = t.id),
       (SELECT count(*) FROM comments c WHERE c.task_id = t.id),
       (SELECT count(*) FROM attachments a WHERE a.task_id = t.id),
       (SELECT count(*) FROM decisions d WHERE d.task_id = t.id AND d.state = 'open'),
       (SELECT count(*) FROM commissions c WHERE c.task_id = t.id
         AND c.state <> 'rejected' AND NOT (c.state = 'done' AND ` + settledSQL + `)),
       (SELECT count(*) FROM shopping_items i WHERE i.task_id = t.id AND i.state = 'open'),
       (SELECT coalesce(sum(i.quantity * i.unit_price_cents), 0) FROM shopping_items i
         WHERE i.task_id = t.id AND i.state = 'open'),
       (SELECT json_object('title', c.title, 'contractor', k.name, 'appointment_start', c.appointment_start,
                           'appointment_end', c.appointment_end, 'appointment_start_time', c.appointment_start_time,
                           'appointment_end_time', c.appointment_end_time)
          FROM commissions c LEFT JOIN contractors k ON k.id = c.contractor_id
         WHERE c.task_id = t.id AND c.state = 'commissioned'
         ORDER BY c.appointment_start IS NULL, c.appointment_start, c.appointment_start_time, c.position, c.id LIMIT 1),
       t.created_at, t.updated_at, t.completed_at
FROM tasks t
JOIN projects p ON p.id = t.project_id
JOIN statuses s ON s.id = t.status_id
`

// TaskSummaries runs the TaskSummary query with the given tail (JOIN … WHERE … ORDER BY …
// LIMIT …) appended. The tail may use the aliases t (tasks), p (projects) and s (the task's
// status). Examples:
//
//	st.TaskSummaries(ctx, q, `WHERE t.project_id = ? AND t.parent_id IS NULL ORDER BY t.position`, projectID)
//	st.TaskSummaries(ctx, q, `JOIN task_dependencies d ON d.blocked_by_id = t.id WHERE d.task_id = ? ORDER BY t.id`, taskID)
//
// The result is never nil. The summaries are complete; apply RestrictTaskSummaries when the
// result can contain tasks of projects the reader is not a member of.
func (s *Store) TaskSummaries(ctx context.Context, q Queryer, tail string, args ...any) ([]TaskSummary, error) {
	rows, err := q.QueryContext(ctx, taskSummarySelect+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []TaskSummary{}
	for rows.Next() {
		var (
			t            TaskSummary
			key          string
			assignees    string
			labels       *string
			inherited    *string
			openBlockers *string
			withBoxes    *string
			notNeeded    bool
			waiting      string
			commissioned *string
			repeatNext   *string
		)
		dest := []any{&t.ID, &key, &t.ProjectID, &t.Number, &t.ParentID, &t.Title, &t.StatusID, &t.StatusCategory, &t.Priority,
			&assignees, &labels, &inherited, &t.PlannedStartDate, &t.DueDate, &t.StartedAt, &t.Repeat, &t.Position, &repeatNext,
			&t.SubtaskCount, &t.SubtaskDoneCount, &t.SubtaskIdleCount, &withBoxes, &openBlockers, &notNeeded, &waiting, &t.BlockedByCount, &t.BlocksCount,
			&t.CommentCount, &t.AttachmentCount, &t.OpenDecisionCount, &t.CommissionOpenCount,
			&t.ShoppingOpenCount, &t.ShoppingOpenCents, &commissioned,
			&t.CreatedAt, &t.UpdatedAt, &t.CompletedAt}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		t.Ref = TaskRef(key, t.Number)
		if err := json.Unmarshal([]byte(assignees), &t.Assignees); err != nil {
			return nil, err
		}
		if withBoxes != nil {
			t.ChecklistCount, t.ChecklistDoneCount = checklist.Count(*withBoxes)
		}
		if notNeeded {
			t.OpenBlockerIDs, t.WaitingDecisions, t.NotNeeded = []int64{}, []DecisionRef{}, &NotNeeded{}
		} else {
			t.OpenBlockerIDs = splitIDs(openBlockers)
			if err := json.Unmarshal([]byte(waiting), &t.WaitingDecisions); err != nil {
				return nil, err
			}
		}
		t.Blocked = len(t.OpenBlockerIDs)+len(t.WaitingDecisions) > 0
		if commissioned != nil {
			if err := json.Unmarshal([]byte(*commissioned), &t.Commissioned); err != nil {
				return nil, err
			}
		}
		if repeatNext != nil {
			if err := json.Unmarshal([]byte(*repeatNext), &t.RepeatNext); err != nil {
				return nil, err
			}
		}
		t.LabelIDs, t.InheritedLabelIDs = splitIDs(labels), splitIDs(inherited)
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return list, s.fillNotNeeded(ctx, q, list)
}

// splitIDs reads what group_concat made of ids; NULL is an empty list, never nil.
func splitIDs(list *string) []int64 {
	ids := []int64{}
	if list == nil {
		return ids
	}
	for _, part := range strings.Split(*list, ",") {
		if id, err := strconv.ParseInt(part, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// HasAssignee says whether the user is one of the task's assignees.
func (t *TaskSummary) HasAssignee(userID int64) bool {
	return slices.ContainsFunc(t.Assignees, func(u User) bool { return u.ID == userID })
}

// TaskSummary returns the summary of one task, or ErrNotFound.
func (s *Store) TaskSummary(ctx context.Context, q Queryer, id int64) (*TaskSummary, error) {
	list, err := s.TaskSummaries(ctx, q, `WHERE t.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// TaskSummariesByID returns the summaries of the given tasks as a map; ids that do not exist
// are missing from it.
func (s *Store) TaskSummariesByID(ctx context.Context, q Queryer, ids []int64) (map[int64]*TaskSummary, error) {
	out := make(map[int64]*TaskSummary, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	ph, args := In(ids)
	list, err := s.TaskSummaries(ctx, q, `WHERE t.id IN (`+ph+`)`, args...)
	if err != nil {
		return nil, err
	}
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out, nil
}

// RestrictTaskSummaries marks, in place, every summary of a project the viewer is not a member
// of as Restricted, so it is sent as {"id", "ref", "restricted": true}. Needed wherever tasks
// of other projects can show up: dependencies, the graph, the todo view's boosted_by.
func (s *Store) RestrictTaskSummaries(ctx context.Context, q Queryer, viewerID int64, lists ...[]TaskSummary) error {
	var visible map[int64]bool
	for _, list := range lists {
		for i := range list {
			if visible == nil {
				ids, err := s.MemberProjectIDs(ctx, q, viewerID)
				if err != nil {
					return err
				}
				visible = make(map[int64]bool, len(ids))
				for _, id := range ids {
					visible[id] = true
				}
			}
			list[i].Restricted = !visible[list[i].ProjectID]
		}
	}
	return nil
}

// TaskRef builds a task reference such as BEE-42.
func TaskRef(projectKey string, number int64) string {
	return projectKey + "-" + strconv.FormatInt(number, 10)
}

// ParseTaskRef splits a reference such as "bee-42" into the (upper-cased) project key and the
// number. ok is false if it does not look like a reference.
func ParseTaskRef(ref string) (projectKey string, number int64, ok bool) {
	i := strings.LastIndexByte(ref, '-')
	if i < 1 || i == len(ref)-1 {
		return "", 0, false
	}
	n, err := strconv.ParseInt(ref[i+1:], 10, 64)
	if err != nil || n < 1 {
		return "", 0, false
	}
	return strings.ToUpper(ref[:i]), n, true
}
