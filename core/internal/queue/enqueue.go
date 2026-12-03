package queue

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var errNoEvent = errors.New("нет события")

// Job — тонкое задание пересчёта (QU-R4).
type Job struct {
	ID             string
	StudentID      string
	Kind           string
	TriggerEventID int64
	CatalogVersion int
}

// Enqueue вставляет задание в tx.
// События с TriggerEventID нет — задание не создаётся (QU-R1).
// Вид берётся из события, не из Job.Kind (QU-R2).
// Один ответ задание не ставит (QU-R3). Ожидающие одного ученика сливаются (QU-R5).
// Архивация отменяет ожидающие (QU-R7).
func Enqueue(ctx context.Context, tx pgx.Tx, job Job) error {
	var eventKind string
	err := tx.QueryRow(ctx, `
		SELECT kind FROM core.journal_event WHERE journal_seq = $1
	`, job.TriggerEventID).Scan(&eventKind)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoEvent
	}
	if err != nil {
		return err
	}
	switch eventKind {
	case "attempt_recorded":
		return nil
	case "student_archived":
		_, err = tx.Exec(ctx, `
			UPDATE queue.job
			SET state = 'cancelled', lease_until = NULL
			WHERE student_id = $1 AND state = 'pending'
		`, job.StudentID)
		return err
	}
	kind, ok := kindForEvent(eventKind)
	if !ok {
		return errors.New("событие не ставит задание")
	}
	return mergePending(ctx, tx, job, kind)
}

func mergePending(ctx context.Context, tx pgx.Tx, job Job, kind string) error {
	var id, pendingKind string
	var trigger int64
	err := tx.QueryRow(ctx, `
		SELECT job_id, kind, trigger_event_id
		FROM queue.job
		WHERE student_id = $1 AND state = 'pending'
		FOR UPDATE
	`, job.StudentID).Scan(&id, &pendingKind, &trigger)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `
			INSERT INTO queue.job (
				job_id, student_id, kind, trigger_event_id, catalog_version, state, attempts
			) VALUES ($1, $2, $3, $4, $5, 'pending', 0)
		`, job.ID, job.StudentID, kind, job.TriggerEventID, job.CatalogVersion)
		return err
	}
	if err != nil {
		return err
	}
	if pendingKind == "model" || kind == "model" {
		kind = "model"
	}
	if trigger < job.TriggerEventID {
		trigger = job.TriggerEventID
	}
	_, err = tx.Exec(ctx, `
		UPDATE queue.job
		SET kind = $2,
		    trigger_event_id = $3,
		    catalog_version = GREATEST(catalog_version, $4)
		WHERE job_id = $1
	`, id, kind, trigger, job.CatalogVersion)
	return err
}

func kindForEvent(eventKind string) (string, bool) {
	switch eventKind {
	case "assignment_submitted", "lesson_marked", "recheck_completed", "manual_verdict":
		return "model", true
	case "exam_date", "catalog_version_loaded", "lesson_cancelled", "lesson_moved", "lesson_skipped", "schedule_rule_set", "plan_reordered":
		return "plan", true
	default:
		return "", false
	}
}
