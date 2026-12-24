package store_test

import (
	"context"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/events"
	"github.com/hobbyquaker/BeeProject/internal/store"
	"github.com/hobbyquaker/BeeProject/internal/todo"
)

// The ranking has to see priorities that arrive through a chain of projects, in both
// directions of the dependencies between them.
func TestTodoRankingLoadsConnectedProjects(t *testing.T) {
	d := dbtest.Open(t)
	s := store.New(d, events.NewHub())
	olga := dbtest.User(t, d, "Olga")
	a, b, c := dbtest.Project(t, d, "AAA", olga), dbtest.Project(t, d, "BBB", olga), dbtest.Project(t, d, "CCC", olga)
	mine := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: a.ID, StatusID: a.Ready, Priority: dbtest.Prio(0)})
	middle := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: b.ID, StatusID: b.Ready})
	far := dbtest.Task(t, d, dbtest.TaskSpec{ProjectID: c.ID, StatusID: c.Ready, Priority: dbtest.Prio(3)})
	dbtest.Dependency(t, d, middle, mine)
	dbtest.Dependency(t, d, far, middle)

	ctx := context.Background()
	rank, err := s.TodoRanking(ctx, s.DB(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := rank.EffectivePriority(mine); got != store.PriorityUrgent {
		t.Errorf("effective priority %s, want urgent", got)
	}
	if e, _ := rank.Entry(mine); e.BoostedBy != far || e.UnblocksCount != 2 {
		t.Errorf("entry %+v", e)
	}
	if rank.State(mine) != todo.StateNext || rank.State(far) != "" || len(rank.Entries()) != 1 {
		t.Errorf("states %q, %q; %d entries", rank.State(mine), rank.State(far), len(rank.Entries()))
	}

	rank, err = s.TodoRanking(ctx, s.DB(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := rank.Entry(far); e.State != todo.StateBlocked || len(e.WaitingFor) != 1 || e.WaitingFor[0] != middle {
		t.Errorf("entry of the blocked task: %+v", e)
	}
}
