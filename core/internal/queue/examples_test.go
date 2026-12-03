package queue_test

import (
	"context"
	"testing"

	"github.com/knowgap-lab/ai-mentor/core/internal/queue"
)

func TestQU_R1_queue01(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seq := insertEvent(t, tx, "assignment_submitted")
	if err := queue.Enqueue(ctx, tx, queue.Job{
		ID:             "job-01",
		StudentID:      "student-01",
		Kind:           "model",
		TriggerEventID: seq,
		CatalogVersion: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if countJobs(t, conn) != 0 {
		t.Fatal("после отката задание осталось")
	}
}

func TestQU_R2_queue02(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seq := insertEvent(t, tx, "assignment_submitted")
	if err := queue.Enqueue(ctx, tx, queue.Job{
		ID:             "job-02",
		StudentID:      "student-01",
		TriggerEventID: seq,
		CatalogVersion: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if countJobs(t, conn) != 1 {
		t.Fatalf("заданий %d", countJobs(t, conn))
	}
	if got := jobKind(t, conn); got != "model" {
		t.Fatalf("kind %s", got)
	}
}
