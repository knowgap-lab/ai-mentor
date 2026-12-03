package queue_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/knowgap-lab/ai-mentor/core/internal/dbtest"
)

func newConn(t *testing.T) *pgx.Conn {
	t.Helper()
	dsn := dbtest.Start(t)
	migrateUp(t, dsn)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS queue.job (
			job_id text PRIMARY KEY,
			student_id text NOT NULL,
			kind text NOT NULL CHECK (kind IN ('model', 'plan')),
			trigger_event_id bigint NOT NULL CHECK (trigger_event_id >= 1),
			catalog_version integer NOT NULL CHECK (catalog_version >= 1),
			state text NOT NULL CHECK (state IN ('pending', 'running', 'done', 'failed', 'cancelled')),
			attempts integer NOT NULL CHECK (attempts >= 0),
			lease_until timestamptz NULL,
			next_attempt_at timestamptz NULL,
			last_read_seq bigint NOT NULL DEFAULT 0
		)
	`); err != nil {
		t.Fatalf("queue.job: %v", err)
	}
	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS compute.plan (
			student_id text NOT NULL,
			catalog_version integer NOT NULL CHECK (catalog_version >= 1),
			PRIMARY KEY (student_id, catalog_version)
		)
	`); err != nil {
		t.Fatalf("compute.plan: %v", err)
	}
	return conn
}

func insertEvent(t *testing.T, tx pgx.Tx, kind string) int64 {
	t.Helper()
	return insertStudentEvent(t, tx, kind, "", time.Time{})
}

func insertStudentEvent(t *testing.T, tx pgx.Tx, kind, student string, at time.Time) int64 {
	t.Helper()
	var seq int64
	var studentID any
	if student != "" {
		studentID = student
	}
	var err error
	if at.IsZero() {
		err = tx.QueryRow(context.Background(), `
			INSERT INTO core.journal_event (kind, payload, student_id)
			VALUES ($1, '{}'::jsonb, $2)
			RETURNING journal_seq
		`, kind, studentID).Scan(&seq)
	} else {
		err = tx.QueryRow(context.Background(), `
			INSERT INTO core.journal_event (kind, payload, student_id, at)
			VALUES ($1, '{}'::jsonb, $2, $3)
			RETURNING journal_seq
		`, kind, studentID, at).Scan(&seq)
	}
	if err != nil {
		t.Fatalf("событие: %v", err)
	}
	return seq
}

func countJobs(t *testing.T, conn *pgx.Conn) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(context.Background(), `SELECT count(*) FROM queue.job`).Scan(&n); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	return n
}

func jobKind(t *testing.T, conn *pgx.Conn) string {
	t.Helper()
	var kind string
	if err := conn.QueryRow(context.Background(), `SELECT kind FROM queue.job`).Scan(&kind); err != nil {
		t.Fatalf("kind: %v", err)
	}
	return kind
}

func jobState(t *testing.T, conn *pgx.Conn, id string) string {
	t.Helper()
	var state string
	if err := conn.QueryRow(context.Background(), `SELECT state FROM queue.job WHERE job_id = $1`, id).Scan(&state); err != nil {
		t.Fatalf("state: %v", err)
	}
	return state
}

func jobTrigger(t *testing.T, conn *pgx.Conn) int64 {
	t.Helper()
	var seq int64
	if err := conn.QueryRow(context.Background(), `SELECT trigger_event_id FROM queue.job`).Scan(&seq); err != nil {
		t.Fatalf("trigger: %v", err)
	}
	return seq
}

func countPlans(t *testing.T, conn *pgx.Conn, student string, version int) int {
	t.Helper()
	var n int
	err := conn.QueryRow(context.Background(), `
		SELECT count(*) FROM compute.plan
		WHERE student_id = $1 AND catalog_version = $2
	`, student, version).Scan(&n)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	return n
}

func countTemplate(t *testing.T, conn *pgx.Conn, template string) int {
	t.Helper()
	var n int
	err := conn.QueryRow(context.Background(), `
		SELECT count(*) FROM core.outbox WHERE template = $1
	`, template).Scan(&n)
	if err != nil {
		t.Fatalf("outbox: %v", err)
	}
	return n
}

var (
	migrateOnce sync.Once
	migrateExe  string
	migrateErr  error
)

func migrateUp(t *testing.T, dsn string) {
	t.Helper()
	exe := migrateBinary(t)
	ctx := context.Background()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = moduleDir(t)
	cmd.Env = append(withoutEnv(os.Environ(), "DATABASE_URL"), "DATABASE_URL="+dsn)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
}

func migrateBinary(t *testing.T) string {
	t.Helper()
	migrateOnce.Do(func() {
		dir, err := os.MkdirTemp("", "ai-mentor-migrate-")
		if err != nil {
			migrateErr = err
			return
		}
		exe := filepath.Join(dir, "migrate")
		mod, err := findModule()
		if err != nil {
			migrateErr = err
			return
		}
		cmd := exec.Command("go", "build", "-mod=readonly", "-o", exe, "./cmd/migrate")
		cmd.Dir = mod
		out, err := cmd.CombinedOutput()
		if err != nil {
			migrateErr = fmt.Errorf("%w\n%s", err, out)
			return
		}
		migrateExe = exe
	})
	if migrateErr != nil {
		t.Fatal(migrateErr)
	}
	return migrateExe
}

func moduleDir(t *testing.T) string {
	t.Helper()
	dir, err := findModule()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func findModule() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if isFile(filepath.Join(dir, "go.mod")) && isFile(filepath.Join(dir, "cmd", "migrate", "main.go")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("модуль core не найден")
		}
		dir = parent
	}
}

func withoutEnv(env []string, key string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env))
	for _, item := range env {
		if !strings.HasPrefix(item, prefix) {
			out = append(out, item)
		}
	}
	return out
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
