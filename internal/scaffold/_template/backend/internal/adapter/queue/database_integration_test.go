package queueinfra

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	mysqladapter "__TANGO_MODULE__/internal/adapter/mysql"
	"__TANGO_MODULE__/internal/config"
	"__TANGO_MODULE__/internal/queue"
)

type integrationJob struct {
	Message string `json:"message"`
}

func (integrationJob) Type() string   { return "test:database-queue" }
func (j integrationJob) Payload() any { return j }

func TestDatabaseQueueDispatchReserveAndComplete(t *testing.T) {
	dsn := os.Getenv("QUEUE_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("QUEUE_TEST_MYSQL_DSN is not set")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()

	for _, table := range []string{"queue_jobs", "queue_locks", "queue_stats"} {
		var name string
		if err := db.QueryRowContext(
			ctx,
			`SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?`,
			table,
		).Scan(&name); err != nil {
			t.Fatalf("required queue table %q is missing; apply database migrations first: %v", table, err)
		}
	}

	taskID := "test-database-queue-" + time.Now().Format("20060102150405.000000000")

	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM queue_locks WHERE job_id = ?`, taskID)
		_, _ = db.ExecContext(ctx, `DELETE FROM queue_jobs WHERE id = ?`, taskID)
	})

	dispatcher := NewDatabaseDispatcher(db)

	options := queue.DispatchOptions{Queue: "default", TaskID: taskID, Retention: time.Minute}
	if _, err := dispatcher.Dispatch(ctx, integrationJob{Message: "hello"}, options); err != nil {
		t.Fatal(err)
	}

	if _, err := dispatcher.Dispatch(ctx, integrationJob{Message: "hello"}, options); !errors.Is(err, queue.ErrDuplicateJob) {
		t.Fatalf("duplicate dispatch error = %v, want ErrDuplicateJob", err)
	}

	registry := queue.NewHandlerRegistry()
	if err := registry.Register(integrationJob{}.Type(), func(context.Context, json.RawMessage) error { return nil }); err != nil {
		t.Fatal(err)
	}

	worker := NewDatabaseWorker(db, config.QueueConfig{
		Concurrency: 1, ShutdownSeconds: 1, Queues: map[string]int{"default": 1},
		Database: config.DatabaseQueueConfig{PollIntervalMilliseconds: 10, ReservationSeconds: 5},
	}, registry, nil)

	job, err := worker.reserve(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}

	if job == nil || job.ID != taskID {
		t.Fatalf("reserved job = %#v, want %s", job, taskID)
	}

	if err := worker.complete(job); err != nil {
		t.Fatal(err)
	}

	stats, err := NewDatabaseInspector(db, map[string]int{"default": 1}).Stats(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}

	if stats.Processed < 1 {
		t.Fatalf("processed = %d, want at least 1", stats.Processed)
	}

	uniqueOptions := queue.DispatchOptions{Queue: "default", UniqueFor: time.Minute}

	uniqueInfo, err := dispatcher.Dispatch(ctx, integrationJob{Message: "unique"}, uniqueOptions)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM queue_locks WHERE job_id = ?`, uniqueInfo.ID)
		_, _ = db.ExecContext(ctx, `DELETE FROM queue_jobs WHERE id = ?`, uniqueInfo.ID)
	})

	uniqueJob, err := worker.reserve(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}

	if uniqueJob == nil || uniqueJob.ID != uniqueInfo.ID {
		t.Fatalf("reserved unique job = %#v, want %s", uniqueJob, uniqueInfo.ID)
	}

	if err := worker.complete(uniqueJob); err != nil {
		t.Fatal(err)
	}

	if _, err := dispatcher.Dispatch(ctx, integrationJob{Message: "unique"}, uniqueOptions); !errors.Is(err, queue.ErrDuplicateJob) {
		t.Fatalf("post-completion unique dispatch error = %v, want ErrDuplicateJob", err)
	}

	db.SetMaxOpenConns(1)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}

	outboxTaskID := "test-database-queue-outbox-" + time.Now().Format("20060102150405.000000000")
	if _, err := dispatcher.Dispatch(mysqladapter.WithTx(ctx, tx), integrationJob{Message: "outbox"}, queue.DispatchOptions{
		Queue: "default", TaskID: outboxTaskID,
	}); err != nil {
		_ = tx.Rollback()

		t.Fatalf("transactional dispatch with MaxOpenConns(1) failed: %v", err)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM queue_jobs WHERE id = ?`, outboxTaskID).Scan(&count); err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatalf("rolled-back transactional job persisted: count = %d", count)
	}
}
