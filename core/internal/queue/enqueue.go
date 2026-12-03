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
// События с TriggerEventID в этой транзакции нет — задание не создаётся (QU-R1).
// Вид берётся из события: assignment_submitted даёт model (QU-R2). Job.Kind не используется.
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
	kind, ok := kindForEvent(eventKind)
	if !ok {
		return errors.New("событие не ставит задание")
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO queue.job (
			job_id, student_id, kind, trigger_event_id, catalog_version, state, attempts
		) VALUES ($1, $2, $3, $4, $5, 'pending', 0)
	`, job.ID, job.StudentID, kind, job.TriggerEventID, job.CatalogVersion)
	return err
}

func kindForEvent(eventKind string) (string, bool) {
	switch eventKind {
	case "assignment_submitted":
		return "model", true
	default:
		return "", false
	}
}
