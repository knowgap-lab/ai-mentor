"""Один проход worker: берёт задание и не пишет в compute.*.

Запуск: DATABASE_URL=... python worker/recalc.py
Печатает job_id взятого задания. Если брать нечего, молчит.
"""

from __future__ import annotations

import os
from datetime import datetime, timezone

import psycopg

CLAIM = """
WITH candidate AS (
    SELECT j.job_id
    FROM queue.job AS j
    WHERE (
        (j.state = 'pending' AND (j.next_attempt_at IS NULL OR j.next_attempt_at <= %s))
        OR (j.state = 'running' AND j.lease_until <= %s)
    )
    AND NOT EXISTS (
        SELECT 1 FROM queue.job AS other
        WHERE other.student_id = j.student_id
          AND other.job_id <> j.job_id
          AND other.state = 'running'
          AND other.lease_until > %s
    )
    ORDER BY j.trigger_event_id
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
UPDATE queue.job
SET state = 'running',
    lease_until = %s + interval '120 seconds',
    last_read_seq = COALESCE((
        SELECT MAX(journal_seq) FROM core.journal_event AS e
        WHERE e.student_id = queue.job.student_id
    ), 0)
WHERE job_id = (SELECT job_id FROM candidate)
RETURNING job_id
"""


def take_one(conn: psycopg.Connection) -> str | None:
    now = datetime.now(timezone.utc)
    with conn.cursor() as cur:
        cur.execute("SET ROLE worker")
        cur.execute(CLAIM, (now, now, now, now))
        row = cur.fetchone()
    conn.commit()
    if row is None:
        return None
    return str(row[0])


def main() -> None:
    dsn = os.environ["DATABASE_URL"]
    with psycopg.connect(dsn) as conn:
        job_id = take_one(conn)
    if job_id is not None:
        print(job_id)


if __name__ == "__main__":
    main()
