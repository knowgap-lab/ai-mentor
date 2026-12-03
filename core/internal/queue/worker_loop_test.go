package queue_test

import (
	"context"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestWorkerLoopTakesOneJob(t *testing.T) {
	conn := newConn(t)
	ctx := context.Background()
	if _, err := conn.Exec(ctx, `
		DO $$ BEGIN
			IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'worker') THEN
				CREATE ROLE worker NOLOGIN;
			END IF;
		END $$;
		GRANT USAGE ON SCHEMA queue, core TO worker;
		GRANT SELECT, UPDATE ON queue.job TO worker;
		GRANT SELECT ON core.journal_event TO worker;
	`); err != nil {
		t.Fatal(err)
	}
	tx := begin(t, conn)
	seq := insertStudentEvent(t, tx, "assignment_submitted", "student-01", time.Time{})
	enqueue(t, tx, "job-py", "student-01", seq, 1)
	commit(t, tx)

	cmd := exec.Command(pythonBin(t), filepath.Join(repoRoot(t), "worker", "recalc.py"))
	cmd.Env = append(os.Environ(), "DATABASE_URL="+connDSN(conn))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("worker: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "job-py" {
		t.Fatalf("stdout %q", out)
	}
	if jobState(t, conn, "job-py") != "running" {
		t.Fatalf("state %s", jobState(t, conn, "job-py"))
	}
	if countPlans(t, conn, "student-01", 1) != 0 {
		t.Fatal("worker записал compute.plan")
	}
}

func connDSN(conn *pgx.Conn) string {
	cfg := conn.Config()
	return (&url.URL{
		Scheme:   "postgres",
		User:     url.User(cfg.User),
		Host:     net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))),
		Path:     "/" + cfg.Database,
		RawQuery: "sslmode=disable",
	}).String()
}

func repoRoot(t *testing.T) string {
	t.Helper()
	return filepath.Dir(moduleDir(t))
}

func pythonBin(t *testing.T) string {
	t.Helper()
	venv := filepath.Join(repoRoot(t), ".venv", "bin", "python")
	if isFile(venv) {
		return venv
	}
	return "python3"
}
