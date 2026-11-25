package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQueueFailureLogOmitsDatabaseErrorDetails(t *testing.T) {
	var output bytes.Buffer
	worker := Worker{Logger: slog.New(slog.NewJSONHandler(&output, nil))}
	worker.logDatabaseFailure(context.Background(), "job_finish", "JOB_FINISH_FAILED",
		&pgconn.PgError{Code: "08006", Message: "private dependency detail"},
		"job_id", uuid.Nil,
	)
	var entry struct {
		Operation string `json:"operation"`
		ErrorCode string `json:"error_code"`
		SQLState  string `json:"sqlstate"`
	}
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Operation != "job_finish" || entry.ErrorCode != "JOB_FINISH_FAILED" || entry.SQLState != "08006" {
		t.Fatalf("missing worker failure diagnostics: %+v", entry)
	}
	if bytes.Contains(output.Bytes(), []byte("private dependency detail")) {
		t.Fatal("worker log contains raw database error details")
	}
}

func TestLeaseIdempotencyCheckpoint(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires migrated database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant, project := uuid.New(), uuid.New()
	defer pool.Exec(ctx, "DELETE FROM kickoff.job WHERE tenant_id=$1", tenant)
	w := Worker{Pool: pool, Lease: time.Minute, Handlers: map[string]Handler{"import": func(context.Context, Job, func(json.RawMessage) error) error { return nil }}}
	id, err := w.Enqueue(ctx, tenant, project, "import", "same", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.Enqueue(ctx, tenant, project, "import", "same", json.RawMessage(`{}`))
	if err != nil || id != again {
		t.Fatal("duplicate job")
	}
	if _, err = w.Enqueue(ctx, tenant, project, "import", "same", json.RawMessage(`{"changed":true}`)); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("idempotency payload conflict missing")
	}
	if _, err = w.Enqueue(ctx, tenant, project, "ssh", "no", json.RawMessage(`{}`)); err == nil {
		t.Fatal("generic execution allowed")
	}
	var wg sync.WaitGroup
	results := make(chan Job, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			j, e := w.claim(ctx)
			if e == nil {
				results <- j
			} else if !errors.Is(e, pgx.ErrNoRows) {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	close(results)
	var first Job
	count := 0
	for j := range results {
		first = j
		count++
	}
	if count != 1 {
		t.Fatalf("claimed %d times", count)
	}
	if err = w.checkpoint(ctx, first, json.RawMessage(`{"row":7}`)); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE kickoff.job SET lease_until=now()-interval '1 second' WHERE job_id=$1", id); err != nil {
		t.Fatal(err)
	}
	next, err := w.claim(ctx)
	if err != nil || next.Token == first.Token || string(next.Checkpoint) != `{"row": 7}` {
		t.Fatal("resume failed", err)
	}
	if err = w.checkpoint(ctx, first, json.RawMessage(`{}`)); !errors.Is(err, ErrLeaseLost) {
		t.Fatal("stale worker wrote checkpoint")
	}
	if err = w.Cancel(ctx, id, uuid.New(), project); err == nil {
		t.Fatal("wrong tenant cancelled job")
	}
	if err = w.Cancel(ctx, id, tenant, project); err != nil {
		t.Fatal(err)
	}
	if err = w.checkpoint(ctx, next, json.RawMessage(`{}`)); !errors.Is(err, ErrLeaseLost) {
		t.Fatal("cancel ignored")
	}
	if err = w.finish(ctx, next, nil); err != nil {
		t.Fatal(err)
	}
	var status string
	if err = pool.QueryRow(ctx, "SELECT status FROM kickoff.job WHERE job_id=$1", id).Scan(&status); err != nil || status != "cancelled" {
		t.Fatal("invalid final status")
	}
	retryID, err := w.Enqueue(ctx, tenant, project, "import", "retry", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE kickoff.job SET max_attempts=2 WHERE job_id=$1", retryID); err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		j, claimErr := w.claim(ctx)
		if claimErr != nil || j.Attempts != attempt {
			t.Fatal("retry claim failed", claimErr)
		}
		if err = w.finish(ctx, j, errors.New("test failure")); err != nil {
			t.Fatal(err)
		}
		if attempt == 1 {
			if _, err = w.claim(ctx); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatal("retry backoff missing")
			}
			if _, err = pool.Exec(ctx, "UPDATE kickoff.job SET available_at=now() WHERE job_id=$1", retryID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = pool.QueryRow(ctx, "SELECT status FROM kickoff.job WHERE job_id=$1", retryID).Scan(&status); err != nil || status != "failed" {
		t.Fatal("retry limit not enforced")
	}
	w.Concurrency = 9
	if err = w.Run(ctx); err == nil {
		t.Fatal("unbounded concurrency accepted")
	}

}
