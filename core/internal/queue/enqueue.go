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
func Enqueue(ctx context.Context, tx pgx.Tx, job Job) error {
	var one int
	err := tx.QueryRow(ctx, `
		SELECT 1 FROM core.journal_event WHERE journal_seq = $1
	`, job.TriggerEventID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoEvent
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO queue.job (
			job_id, student_id, kind, trigger_event_id, catalog_version, state, attempts
		) VALUES ($1, $2, $3, $4, $5, 'pending', 0)
	`, job.ID, job.StudentID, job.Kind, job.TriggerEventID, job.CatalogVersion)
	return err
}
