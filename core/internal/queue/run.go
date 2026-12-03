package queue

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	leaseFor    = 120 * time.Second
	backoffBase = 30 * time.Second
)

// Claim берёт одно задание на 120 с.
// Просроченную аренду забирает другой вызов (QU-R8).
// Второе задание того же ученика не берётся, пока первое в аренде (QU-R9).
func Claim(ctx context.Context, tx pgx.Tx, now time.Time) (Job, bool, error) {
	var job Job
	err := tx.QueryRow(ctx, `
		WITH candidate AS (
			SELECT j.job_id
			FROM queue.job AS j
			WHERE (
				(j.state = 'pending' AND (j.next_attempt_at IS NULL OR j.next_attempt_at <= $1))
				OR (j.state = 'running' AND j.lease_until <= $1)
			)
			AND NOT EXISTS (
				SELECT 1 FROM queue.job AS other
				WHERE other.student_id = j.student_id
				  AND other.job_id <> j.job_id
				  AND other.state = 'running'
				  AND other.lease_until > $1
			)
			ORDER BY j.trigger_event_id
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		UPDATE queue.job
		SET state = 'running',
		    lease_until = $1 + interval '120 seconds',
		    last_read_seq = COALESCE((
		        SELECT MAX(journal_seq) FROM core.journal_event AS e
		        WHERE e.student_id = queue.job.student_id
		    ), 0)
		WHERE job_id = (SELECT job_id FROM candidate)
		RETURNING job_id, student_id, kind, trigger_event_id, catalog_version
	`, now).Scan(&job.ID, &job.StudentID, &job.Kind, &job.TriggerEventID, &job.CatalogVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	return job, true, nil
}

// Complete записывает план этой версии каталога.
// Более новый план уже есть — эта версия не пишется (QU-R6).
// После аренды пришло событие — план не пишется, задание снова pending (QU-R10).
func Complete(ctx context.Context, tx pgx.Tx, jobID string) error {
	var student string
	var catalog, readSeq int
	var read int64
	err := tx.QueryRow(ctx, `
		SELECT student_id, catalog_version, last_read_seq
		FROM queue.job WHERE job_id = $1
	`, jobID).Scan(&student, &catalog, &read)
	if err != nil {
		return err
	}
	readSeq = int(read)
	var newest int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(journal_seq), 0)
		FROM core.journal_event WHERE student_id = $1
	`, student).Scan(&newest); err != nil {
		return err
	}
	if newest > int64(readSeq) {
		_, err = tx.Exec(ctx, `
			UPDATE queue.job
			SET state = 'pending', lease_until = NULL, trigger_event_id = $2, last_read_seq = 0
			WHERE job_id = $1
		`, jobID, newest)
		return err
	}
	var stored int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(catalog_version), 0)
		FROM compute.plan WHERE student_id = $1
	`, student).Scan(&stored); err != nil {
		return err
	}
	if stored > catalog {
		_, err = tx.Exec(ctx, `
			UPDATE queue.job
			SET state = 'pending', lease_until = NULL, catalog_version = $2
			WHERE job_id = $1
		`, jobID, stored)
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO compute.plan (student_id, catalog_version)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, student, catalog); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE queue.job SET state = 'done', lease_until = NULL WHERE job_id = $1
	`, jobID)
	return err
}

// Fail увеличивает счётчик. Пауза 30 с · 2^(попытка−1).
// Пятая ошибка — failed и одна тревога владельцу (QU-R12).
func Fail(ctx context.Context, tx pgx.Tx, jobID string, now time.Time) error {
	var attempts int
	err := tx.QueryRow(ctx, `
		UPDATE queue.job
		SET attempts = attempts + 1
		WHERE job_id = $1 AND state = 'running'
		RETURNING attempts
	`, jobID).Scan(&attempts)
	if err != nil {
		return err
	}
	if attempts >= 5 {
		if _, err := tx.Exec(ctx, `
			UPDATE queue.job
			SET state = 'failed', lease_until = NULL
			WHERE job_id = $1
		`, jobID); err != nil {
			return err
		}
		return alert(ctx, tx, "ops_alert:"+jobID, "ops_alert", "owner", "owner")
	}
	pause := backoffBase << (attempts - 1)
	_, err = tx.Exec(ctx, `
		UPDATE queue.job
		SET state = 'pending', lease_until = NULL, next_attempt_at = $2
		WHERE job_id = $1
	`, jobID, now.Add(pause))
	return err
}

// AlertLag ставит одну тревогу репетитору на ученика,
// если самое старое необработанное событие старше 15 минут (QU-R14).
func AlertLag(ctx context.Context, tx pgx.Tx, now time.Time) error {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT e.student_id
		FROM core.journal_event AS e
		WHERE e.student_id IS NOT NULL
		  AND e.at <= $1::timestamptz - interval '15 minutes'
		  AND NOT EXISTS (
		      SELECT 1 FROM queue.job AS j
		      WHERE j.student_id = e.student_id
		        AND j.state = 'done'
		        AND j.last_read_seq >= e.journal_seq
		  )
	`, now)
	if err != nil {
		return err
	}
	defer rows.Close()
	var students []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		students = append(students, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range students {
		if err := alert(ctx, tx, "recalc_lag:"+id, "recalc_lag", "tutor", id); err != nil {
			return err
		}
	}
	return nil
}

func alert(ctx context.Context, tx pgx.Tx, dedup, template, recipientKind, recipientID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO core.outbox (
			id, kind, payload, dedup_key, recipient_kind, recipient_id, template, params, state
		) VALUES (
			$1, $2, '{}'::jsonb, $1, $3, $4, $2, '{}'::jsonb, 'pending'
		)
		ON CONFLICT (dedup_key) DO NOTHING
	`, dedup, template, recipientKind, recipientID)
	return err
}
