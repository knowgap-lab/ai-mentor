package queue_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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

func TestQU_R2_queue03(t *testing.T) {
	conn := newConn(t)
	tx := begin(t, conn)
	seq := insertStudentEvent(t, tx, "exam_date", "student-01", time.Time{})
	enqueue(t, tx, "job-03", "student-01", seq, 1)
	commit(t, tx)
	if countJobs(t, conn) != 1 || jobKind(t, conn) != "plan" {
		t.Fatalf("jobs %d kind %s", countJobs(t, conn), jobKind(t, conn))
	}
}

func TestQU_R3_queue04(t *testing.T) {
	conn := newConn(t)
	tx := begin(t, conn)
	seq := insertStudentEvent(t, tx, "attempt_recorded", "student-01", time.Time{})
	enqueue(t, tx, "job-04", "student-01", seq, 1)
	commit(t, tx)
	if countJobs(t, conn) != 0 {
		t.Fatalf("заданий %d", countJobs(t, conn))
	}
}

func TestQU_R5_queue05(t *testing.T) {
	conn := newConn(t)
	tx := begin(t, conn)
	planSeq := insertStudentEvent(t, tx, "exam_date", "student-01", time.Time{})
	enqueue(t, tx, "job-plan", "student-01", planSeq, 1)
	modelSeq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-model", "student-01", modelSeq, 1)
	commit(t, tx)
	if countJobs(t, conn) != 1 || jobKind(t, conn) != "model" || jobTrigger(t, conn) != modelSeq {
		t.Fatalf("jobs %d kind %s trigger %d want %d", countJobs(t, conn), jobKind(t, conn), jobTrigger(t, conn), modelSeq)
	}
}

func TestQU_R6_queue06(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `
		INSERT INTO compute.plan (student_id, catalog_version) VALUES ('student-01', 7)
	`); err != nil {
		t.Fatal(err)
	}
	tx := begin(t, conn)
	seq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-06", "student-01", seq, 6)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	if _, ok, err := queue.Claim(ctx, tx, now); err != nil || !ok {
		t.Fatalf("claim ok=%v err=%v", ok, err)
	}
	if err := queue.Complete(ctx, tx, "job-06"); err != nil {
		t.Fatal(err)
	}
	commit(t, tx)
	if countPlans(t, conn, "student-01", 6) != 0 {
		t.Fatal("план версии 6 записан")
	}
}

func TestQU_R7_queue07(t *testing.T) {
	conn := newConn(t)
	tx := begin(t, conn)
	seq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-07", "student-01", seq, 1)
	archived := insertStudentEvent(t, tx, "student_archived", "student-01", time.Time{})
	enqueue(t, tx, "job-archive", "student-01", archived, 1)
	commit(t, tx)
	if jobState(t, conn, "job-07") != "cancelled" {
		t.Fatalf("state %s", jobState(t, conn, "job-07"))
	}
}

func TestQU_R8_queue08(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	tx := begin(t, conn)
	seq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-08", "student-01", seq, 1)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	first, ok, err := queue.Claim(ctx, tx, now)
	if err != nil || !ok || first.ID != "job-08" {
		t.Fatalf("first %+v ok=%v err=%v", first, ok, err)
	}
	if _, ok, err := queue.Claim(ctx, tx, now.Add(119*time.Second)); err != nil || ok {
		t.Fatalf("рано ok=%v err=%v", ok, err)
	}
	second, ok, err := queue.Claim(ctx, tx, now.Add(120*time.Second))
	if err != nil || !ok || second.ID != "job-08" {
		t.Fatalf("second %+v ok=%v err=%v", second, ok, err)
	}
	commit(t, tx)
}

func TestQU_R9_queue09(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	tx := begin(t, conn)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	seq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-09a", "student-01", seq, 1)
	if _, ok, err := queue.Claim(ctx, tx, now); err != nil || !ok {
		t.Fatalf("claim ok=%v err=%v", ok, err)
	}
	if _, ok, err := queue.Claim(ctx, tx, now); err != nil || ok {
		t.Fatalf("второе взято ok=%v err=%v", ok, err)
	}
	if err := queue.Complete(ctx, tx, "job-09a"); err != nil {
		t.Fatal(err)
	}
	seq2 := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-09b", "student-01", seq2, 1)
	second, ok, err := queue.Claim(ctx, tx, now)
	if err != nil || !ok || second.ID != "job-09b" {
		t.Fatalf("second %+v ok=%v err=%v", second, ok, err)
	}
	commit(t, tx)
	if jobState(t, conn, "job-09a") != "done" || jobState(t, conn, "job-09b") != "running" {
		t.Fatalf("a %s b %s", jobState(t, conn, "job-09a"), jobState(t, conn, "job-09b"))
	}
}

func TestQU_R10_queue10(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	tx := begin(t, conn)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	seq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-10", "student-01", seq, 1)
	if _, ok, err := queue.Claim(ctx, tx, now); err != nil || !ok {
		t.Fatalf("claim ok=%v err=%v", ok, err)
	}
	newer := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	if err := queue.Complete(ctx, tx, "job-10"); err != nil {
		t.Fatal(err)
	}
	commit(t, tx)
	if countPlans(t, conn, "student-01", 1) != 0 || jobState(t, conn, "job-10") != "pending" || jobTrigger(t, conn) != newer {
		t.Fatalf("state %s trigger %d want %d plans %d", jobState(t, conn, "job-10"), jobTrigger(t, conn), newer, countPlans(t, conn, "student-01", 1))
	}
}

func TestQU_R12_queue11(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	tx := begin(t, conn)
	seq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-11", "student-01", seq, 1)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	for attempt := 1; attempt <= 5; attempt++ {
		if _, ok, err := queue.Claim(ctx, tx, now); err != nil || !ok {
			t.Fatalf("claim %d ok=%v err=%v", attempt, ok, err)
		}
		if err := queue.Fail(ctx, tx, "job-11", now); err != nil {
			t.Fatal(err)
		}
		now = now.Add(backoffForTest(attempt))
	}
	commit(t, tx)
	if jobState(t, conn, "job-11") != "failed" || countTemplate(t, conn, "ops_alert") != 1 {
		t.Fatalf("state %s alerts %d", jobState(t, conn, "job-11"), countTemplate(t, conn, "ops_alert"))
	}
}

func TestQU_R14_queue12(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	tx := begin(t, conn)
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	insertStudentEvent(t, tx, "assignment_submitted", "student-01", now.Add(-16*time.Minute))
	if err := queue.AlertLag(ctx, tx, now); err != nil {
		t.Fatal(err)
	}
	if err := queue.AlertLag(ctx, tx, now); err != nil {
		t.Fatal(err)
	}
	commit(t, tx)
	if countTemplate(t, conn, "recalc_lag") != 1 {
		t.Fatalf("тревог %d", countTemplate(t, conn, "recalc_lag"))
	}
}

func TestQU_R16_queue13(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'worker') THEN
				CREATE ROLE worker NOLOGIN;
			END IF;
		END $$;
		GRANT USAGE ON SCHEMA core TO worker;
	`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = conn.Exec(context.Background(), `RESET ROLE`)
	})
	if _, err := conn.Exec(ctx, `SET ROLE worker`); err != nil {
		t.Fatal(err)
	}
	_, err := conn.Exec(ctx, `SELECT display_name FROM core.student_pii`)
	if err == nil {
		t.Fatal("worker прочитал таблицу ПДн")
	}
}

func begin(t *testing.T, conn *pgx.Conn) pgx.Tx {
	t.Helper()
	tx, err := conn.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func commit(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func enqueue(t *testing.T, tx pgx.Tx, id, student string, seq int64, catalog int) {
	t.Helper()
	if err := queue.Enqueue(context.Background(), tx, queue.Job{
		ID:             id,
		StudentID:      student,
		TriggerEventID: seq,
		CatalogVersion: catalog,
	}); err != nil {
		t.Fatal(err)
	}
}

func backoffForTest(attempt int) time.Duration {
	return 30 * time.Second * time.Duration(int(1)<<(attempt-1))
}
