package queueinfra

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	mysqladapter "__TANGO_MODULE__/internal/adapter/mysql"
	appclock "__TANGO_MODULE__/internal/clock"
	"__TANGO_MODULE__/internal/config"
	"__TANGO_MODULE__/internal/queue"
)

const (
	jobStatusPending   = "pending"
	jobStatusActive    = "active"
	jobStatusRetry     = "retry"
	jobStatusFailed    = "failed"
	jobStatusCompleted = "completed"
	defaultMaxRetry    = 25
	cleanupInterval    = 30 * time.Second
	cleanupLockBatch   = 500
	statsFlushInterval = 2 * time.Second
)

type DatabaseDispatcher struct {
	db    *sql.DB
	clock appclock.Clock
}

type DatabaseWorker struct {
	db              *sql.DB
	cfg             config.QueueConfig
	registry        *queue.HandlerRegistry
	weightedQueues  []string
	uniqueQueues    []string
	pollInterval    time.Duration
	reservation     time.Duration
	reclaimInterval time.Duration
	shutdownTimeout time.Duration
	logger          *slog.Logger
	clock           appclock.Clock

	cleanupMu   sync.Mutex
	nextCleanup time.Time

	reclaimMu   sync.Mutex
	nextReclaim time.Time

	statsMu      sync.Mutex
	pendingStats map[string]int64
	batchedStats atomic.Bool
}

type DatabaseInspector struct {
	db     *sql.DB
	queues map[string]int
	clock  appclock.Clock
}

func NewDatabaseDispatcher(db *sql.DB) *DatabaseDispatcher {
	return &DatabaseDispatcher{db: db, clock: appclock.Real{}}
}

func (d *DatabaseDispatcher) SetClock(value appclock.Clock) {
	if value != nil {
		d.clock = value
	}
}

func (d *DatabaseDispatcher) Close() error { return nil }

func (d *DatabaseDispatcher) Dispatch(ctx context.Context, job queue.Job, options queue.DispatchOptions) (*queue.JobInfo, error) {
	payload, err := json.Marshal(job.Payload())
	if err != nil {
		return nil, fmt.Errorf("marshal job %q: %w", job.Type(), err)
	}

	queueName := options.Queue
	if queueName == "" {
		queueName = "default"
	}

	now := d.clock.Now()

	availableAt := options.ProcessAt
	if availableAt.IsZero() {
		availableAt = now
	}

	maxRetry := options.MaxRetry
	if maxRetry <= 0 {
		maxRetry = defaultMaxRetry
	}

	record := databaseJob{
		ID:             chooseJobID(options.TaskID),
		Queue:          queueName,
		Type:           job.Type(),
		Payload:        payload,
		Status:         jobStatusPending,
		MaxRetry:       maxRetry,
		TimeoutSeconds: durationSeconds(options.Timeout),
		RetentionSecs:  durationSeconds(options.Retention),
		AvailableAt:    availableAt,
	}
	locks := dispatchLocks(record.ID, queueName, job.Type(), payload, options, now)

	if tx, ok := mysqladapter.TxFromContext(ctx); ok {
		err = insertDatabaseJobTx(ctx, tx, record, locks, now)
	} else {
		err = withTx(ctx, d.db, func(tx *sql.Tx) error {
			return insertDatabaseJobTx(ctx, tx, record, locks, now)
		})
	}

	if isDuplicateKey(err) {
		return nil, queue.ErrDuplicateJob
	}

	if err != nil {
		return nil, err
	}

	return &queue.JobInfo{ID: record.ID, Queue: record.Queue}, nil
}

func insertDatabaseJobTx(ctx context.Context, tx *sql.Tx, record databaseJob, locks []databaseLock, now time.Time) error {
	for _, lock := range locks {
		if lock.ExpiresAt != nil {
			if _, err := tx.ExecContext(ctx, `DELETE FROM queue_locks WHERE lock_key = ? AND expires_at <= ?`, lock.LockKey, now); err != nil {
				return err
			}
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO queue_jobs (id, queue, type, payload, status, attempts, max_retry, timeout_seconds, retention_secs, available_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`,
		record.ID, record.Queue, record.Type, string(record.Payload), record.Status,
		record.MaxRetry, record.TimeoutSeconds, record.RetentionSecs, record.AvailableAt,
	); err != nil {
		return err
	}

	for _, lock := range locks {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO queue_locks (lock_key, job_id, expires_at) VALUES (?, ?, ?)`,
			lock.LockKey, lock.JobID, nullableTime(lock.ExpiresAt),
		); err != nil {
			return err
		}
	}

	return nil
}

func NewDatabaseWorker(db *sql.DB, cfg config.QueueConfig, registry *queue.HandlerRegistry, logger *slog.Logger) *DatabaseWorker {
	if logger == nil {
		logger = slog.Default()
	}

	weighted := weightedQueueNames(cfg.Queues)
	unique := uniqueQueueNames(cfg.Queues)
	reservation := time.Duration(cfg.Database.ReservationSeconds) * time.Second
	reclaimInterval := max(reservation/3, 5*time.Second)

	return &DatabaseWorker{
		db:              db,
		cfg:             cfg,
		registry:        registry,
		weightedQueues:  weighted,
		uniqueQueues:    unique,
		pollInterval:    time.Duration(cfg.Database.PollIntervalMilliseconds) * time.Millisecond,
		reservation:     reservation,
		reclaimInterval: reclaimInterval,
		shutdownTimeout: time.Duration(cfg.ShutdownSeconds) * time.Second,
		logger:          logger,
		clock:           appclock.Real{},
		pendingStats:    make(map[string]int64),
	}
}

func (w *DatabaseWorker) SetClock(value appclock.Clock) {
	if value != nil {
		w.clock = value
	}
}

func (w *DatabaseWorker) Run(ctx context.Context) error {
	if len(w.weightedQueues) == 0 {
		return errors.New("at least one queue must be configured")
	}

	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	w.batchedStats.Store(true)
	defer func() {
		w.batchedStats.Store(false)
		w.flushStats(context.Background())
	}()

	statsDone := make(chan struct{})
	go w.runStatsFlusher(workerCtx, statsDone)

	concurrency := max(w.cfg.Concurrency, 1)
	sem := make(chan struct{}, concurrency)

	var workers sync.WaitGroup

	workers.Add(1)

	go func() {
		defer workers.Done()

		w.pollLoop(workerCtx, sem, &workers)
	}()

	<-ctx.Done()
	cancel()

	done := make(chan struct{})

	go func() {
		workers.Wait()
		<-statsDone
		close(done)
	}()

	timer := time.NewTimer(w.shutdownTimeout)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		w.logger.WarnContext(ctx, "database queue shutdown timed out")
	}

	return nil
}

func (w *DatabaseWorker) pollLoop(ctx context.Context, sem chan struct{}, workers *sync.WaitGroup) {
	index := 0
	emptyQueues := make(map[string]struct{}, len(w.uniqueQueues))

	for {
		select {
		case <-ctx.Done():
			return
		case sem <- struct{}{}:
		}

		queueName := w.weightedQueues[index]
		index = (index + 1) % len(w.weightedQueues)

		if _, empty := emptyQueues[queueName]; empty {
			<-sem

			if len(emptyQueues) >= len(w.uniqueQueues) {
				clear(emptyQueues)

				if !sleepContext(ctx, w.pollInterval) {
					return
				}
			}

			continue
		}

		job, err := w.reserve(ctx, queueName)
		if err != nil || job == nil {
			<-sem

			if err != nil && !errors.Is(err, context.Canceled) {
				w.logger.ErrorContext(ctx, "database queue reservation failed", "error", err)

				clear(emptyQueues)

				if !sleepContext(ctx, w.pollInterval) {
					return
				}

				continue
			}

			emptyQueues[queueName] = struct{}{}
			if len(emptyQueues) >= len(w.uniqueQueues) {
				clear(emptyQueues)

				if !sleepContext(ctx, w.pollInterval) {
					return
				}
			}

			continue
		}

		clear(emptyQueues)

		workers.Add(1)

		go func(reserved *databaseJob) {
			defer workers.Done()
			defer func() { <-sem }()

			w.process(ctx, reserved)
		}(job)
	}
}

func sleepContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (w *DatabaseWorker) reserve(ctx context.Context, queueName string) (*databaseJob, error) {
	now := w.clock.Now()
	w.maybeCleanup(ctx, now)
	w.maybeReclaimLeases(ctx, now)

	return reserveDatabaseJob(ctx, w.db, queueName, now, w.reservation)
}

func (w *DatabaseWorker) maybeReclaimLeases(ctx context.Context, now time.Time) {
	w.reclaimMu.Lock()
	if now.Before(w.nextReclaim) {
		w.reclaimMu.Unlock()
		return
	}

	w.nextReclaim = now.Add(w.reclaimInterval)
	w.reclaimMu.Unlock()

	if err := reclaimExpiredLeases(ctx, w.db, now); err != nil && !errors.Is(err, context.Canceled) {
		w.logger.WarnContext(ctx, "database queue lease reclaim failed", "error", err)
	}
}

func (w *DatabaseWorker) process(workerCtx context.Context, job *databaseJob) {
	handler, ok := w.registry.Lookup(job.Type)
	if !ok {
		if err := w.fail(job, fmt.Errorf("no handler registered for %q", job.Type)); err != nil {
			w.logger.ErrorContext(workerCtx, "database queue failure transition failed", "job_id", job.ID, "error", err)
		}

		return
	}

	handlerCtx := workerCtx

	cancel := func() {}
	if job.TimeoutSeconds > 0 {
		handlerCtx, cancel = context.WithTimeout(workerCtx, time.Duration(job.TimeoutSeconds)*time.Second)
	}
	defer cancel()

	heartbeatDone := make(chan struct{})
	go w.heartbeat(handlerCtx, job, heartbeatDone)

	err := runHandler(handler, handlerCtx, json.RawMessage(job.Payload))

	close(heartbeatDone)

	if err == nil {
		err = handlerCtx.Err()
	}

	if err != nil {
		if updateErr := w.fail(job, err); updateErr != nil {
			w.logger.ErrorContext(workerCtx, "database queue failure transition failed", "job_id", job.ID, "error", updateErr)
		}

		return
	}

	if err := w.complete(job); err != nil {
		w.logger.ErrorContext(workerCtx, "database queue completion failed", "job_id", job.ID, "error", err)
	}
}

func runHandler(handler queue.Handler, ctx context.Context, payload json.RawMessage) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("job handler panic: %v", recovered)
		}
	}()

	return handler(ctx, payload)
}

func (w *DatabaseWorker) heartbeat(ctx context.Context, job *databaseJob, done <-chan struct{}) {
	interval := w.reservation / 3
	if interval < time.Second {
		interval = time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			if _, err := w.db.ExecContext(
				ctx,
				`UPDATE queue_jobs SET leased_until = ? WHERE id = ? AND status = ? AND lease_token = ?`,
				w.clock.Now().Add(w.reservation), job.ID, jobStatusActive, *job.LeaseToken,
			); err != nil {
				w.logger.WarnContext(ctx, "database queue heartbeat failed", "job_id", job.ID, "error", err)
			}
		}
	}
}

func (w *DatabaseWorker) complete(job *databaseJob) error {
	now := w.clock.Now()
	ctx := context.Background()
	completed := false

	err := withTx(ctx, w.db, func(tx *sql.Tx) error {
		var (
			result sql.Result
			err    error
		)

		if job.RetentionSecs <= 0 {
			result, err = tx.ExecContext(
				ctx,
				`DELETE FROM queue_jobs WHERE id = ? AND status = ? AND lease_token = ?`,
				job.ID, jobStatusActive, *job.LeaseToken,
			)
		} else {
			expiresAt := now.Add(time.Duration(job.RetentionSecs) * time.Second)
			result, err = tx.ExecContext(
				ctx,
				`UPDATE queue_jobs SET status = ?, completed_at = ?, expires_at = ?, lease_token = NULL, leased_until = NULL
				WHERE id = ? AND status = ? AND lease_token = ?`,
				jobStatusCompleted, now, expiresAt, job.ID, jobStatusActive, *job.LeaseToken,
			)
		}

		if err != nil {
			return err
		}

		affected, err := result.RowsAffected()
		if err != nil || affected == 0 {
			return err
		}

		if job.RetentionSecs <= 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM queue_locks WHERE job_id = ? AND expires_at IS NULL`, job.ID); err != nil {
				return err
			}
		}

		completed = true

		return nil
	})
	if err != nil || !completed {
		return err
	}

	w.recordProcessed(job.Queue)

	if !w.batchedStats.Load() {
		w.flushStats(ctx)
	}

	return nil
}

func (w *DatabaseWorker) recordProcessed(queueName string) {
	w.statsMu.Lock()
	w.pendingStats[queueName]++
	w.statsMu.Unlock()
}

func (w *DatabaseWorker) runStatsFlusher(ctx context.Context, done chan<- struct{}) {
	defer close(done)

	ticker := time.NewTicker(statsFlushInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.flushStats(ctx)
		}
	}
}

func (w *DatabaseWorker) flushStats(ctx context.Context) {
	w.statsMu.Lock()
	if len(w.pendingStats) == 0 {
		w.statsMu.Unlock()
		return
	}

	snapshot := w.pendingStats
	w.pendingStats = make(map[string]int64, len(snapshot))
	w.statsMu.Unlock()

	for queueName, delta := range snapshot {
		if delta <= 0 {
			continue
		}

		if _, err := w.db.ExecContext(
			ctx,
			`INSERT INTO queue_stats (queue, processed_total) VALUES (?, ?)
			ON DUPLICATE KEY UPDATE processed_total = processed_total + ?`,
			queueName, delta, delta,
		); err != nil {
			w.logger.WarnContext(ctx, "database queue stats flush failed", "queue", queueName, "error", err)

			w.statsMu.Lock()
			w.pendingStats[queueName] += delta
			w.statsMu.Unlock()
		}
	}
}

func (w *DatabaseWorker) maybeCleanup(ctx context.Context, now time.Time) {
	w.cleanupMu.Lock()
	if now.Before(w.nextCleanup) {
		w.cleanupMu.Unlock()
		return
	}

	w.nextCleanup = now.Add(cleanupInterval)
	w.cleanupMu.Unlock()
	w.cleanup(ctx, now)
}

func (w *DatabaseWorker) cleanup(ctx context.Context, now time.Time) {
	if _, err := w.db.ExecContext(ctx, `DELETE FROM queue_locks WHERE expires_at <= ? LIMIT ?`, now, cleanupLockBatch); err != nil {
		w.logger.WarnContext(ctx, "database queue lock cleanup failed", "error", err)
	}

	ids, err := queryStringColumn(
		ctx,
		w.db,
		`SELECT id FROM queue_jobs WHERE status = ? AND expires_at <= ? LIMIT 100`,
		jobStatusCompleted, now,
	)
	if err != nil || len(ids) == 0 {
		if err != nil {
			w.logger.WarnContext(ctx, "database queue cleanup scan failed", "error", err)
		}

		return
	}

	placeholders := inPlaceholders(len(ids))
	args := stringArgs(ids)

	if err := withTx(ctx, w.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM queue_locks WHERE job_id IN (`+placeholders+`) AND expires_at IS NULL`, args...); err != nil {
			return err
		}

		_, err := tx.ExecContext(ctx, `DELETE FROM queue_jobs WHERE id IN (`+placeholders+`)`, args...)

		return err
	}); err != nil {
		w.logger.WarnContext(ctx, "database queue completed-job cleanup failed", "error", err)
	}
}

func (w *DatabaseWorker) fail(job *databaseJob, handlerErr error) error {
	now := w.clock.Now()
	status := jobStatusRetry

	availableAt := now.Add(retryDelay(job.Attempts))
	if job.Attempts > job.MaxRetry {
		status = jobStatusFailed
		availableAt = now
	}

	message := handlerErr.Error()

	_, err := w.db.ExecContext(
		context.Background(),
		`UPDATE queue_jobs
		SET status = ?, available_at = ?, last_error = ?, last_failed_at = ?, lease_token = NULL, leased_until = NULL
		WHERE id = ? AND status = ? AND lease_token = ?`,
		status, availableAt, message, now, job.ID, jobStatusActive, *job.LeaseToken,
	)

	return err
}

func NewDatabaseInspector(db *sql.DB, configuredQueues map[string]int) *DatabaseInspector {
	return &DatabaseInspector{db: db, queues: configuredQueues, clock: appclock.Real{}}
}

func (i *DatabaseInspector) SetClock(value appclock.Clock) {
	if value != nil {
		i.clock = value
	}
}

func (i *DatabaseInspector) Close() error { return nil }

func (i *DatabaseInspector) Queues(ctx context.Context) ([]string, error) {
	names := make(map[string]struct{}, len(i.queues))
	for name := range i.queues {
		names[name] = struct{}{}
	}

	stored, err := queryStringColumn(ctx, i.db, `SELECT DISTINCT queue FROM queue_jobs`)
	if err != nil {
		return nil, err
	}

	for _, name := range stored {
		names[name] = struct{}{}
	}

	statQueues, err := queryStringColumn(ctx, i.db, `SELECT DISTINCT queue FROM queue_stats`)
	if err != nil {
		return nil, err
	}

	for _, name := range statQueues {
		names[name] = struct{}{}
	}

	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}

	sort.Strings(result)

	return result, nil
}

func (i *DatabaseInspector) Stats(ctx context.Context, queueName string) (queue.QueueStats, error) {
	now := i.clock.Now()

	var stats queue.QueueStats

	err := i.db.QueryRowContext(
		ctx,
		`SELECT
			COALESCE(SUM(CASE WHEN status = ? AND available_at <= ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? AND available_at > ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = ? THEN 1 ELSE 0 END), 0)
		FROM queue_jobs
		WHERE queue = ?`,
		jobStatusPending, now, jobStatusActive, jobStatusPending, now, jobStatusRetry, jobStatusFailed, queueName,
	).Scan(&stats.Pending, &stats.Active, &stats.Scheduled, &stats.Retry, &stats.Failed)
	if err != nil {
		return queue.QueueStats{}, err
	}

	var processed int64

	err = i.db.QueryRowContext(ctx, `SELECT processed_total FROM queue_stats WHERE queue = ?`, queueName).Scan(&processed)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return queue.QueueStats{}, err
	}

	stats.Processed = processed

	return stats, nil
}

func (i *DatabaseInspector) Failed(ctx context.Context, queueName string, limit int) ([]queue.FailedJob, error) {
	rows, err := i.db.QueryContext(
		ctx,
		`SELECT id, queue, type, attempts, max_retry, last_failed_at, last_error
		FROM queue_jobs
		WHERE queue = ? AND status = ?
		ORDER BY last_failed_at DESC
		LIMIT ?`,
		queueName, jobStatusFailed, limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := make([]queue.FailedJob, 0)

	for rows.Next() {
		var (
			item         queue.FailedJob
			attempts     int
			lastFailedAt sql.NullTime
			lastError    sql.NullString
		)

		if err := rows.Scan(&item.ID, &item.Queue, &item.Type, &attempts, &item.MaxRetry, &lastFailedAt, &lastError); err != nil {
			return nil, err
		}

		item.Retried = max(attempts-1, 0)
		if lastFailedAt.Valid {
			item.LastFailedAt = lastFailedAt.Time
		}

		if lastError.Valid {
			item.LastError = lastError.String
		}

		result = append(result, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func (i *DatabaseInspector) Retry(ctx context.Context, queueName, id string) (int, error) {
	var (
		result sql.Result
		err    error
	)

	if id == "all" {
		result, err = i.db.ExecContext(
			ctx,
			`UPDATE queue_jobs
			SET status = ?, attempts = 0, available_at = ?, last_error = NULL, last_failed_at = NULL
			WHERE queue = ? AND status = ?`,
			jobStatusRetry, i.clock.Now(), queueName, jobStatusFailed,
		)
	} else {
		result, err = i.db.ExecContext(
			ctx,
			`UPDATE queue_jobs
			SET status = ?, attempts = 0, available_at = ?, last_error = NULL, last_failed_at = NULL
			WHERE queue = ? AND status = ? AND id = ?`,
			jobStatusRetry, i.clock.Now(), queueName, jobStatusFailed, id,
		)
	}

	if err != nil {
		return 0, err
	}

	affected, err := result.RowsAffected()

	return int(affected), err
}

func (i *DatabaseInspector) Delete(ctx context.Context, queueName, id string) (int, error) {
	var affected int64

	err := withTx(ctx, i.db, func(tx *sql.Tx) error {
		var (
			rows *sql.Rows
			err  error
		)

		if id == "all" {
			rows, err = tx.QueryContext(
				ctx,
				`SELECT id FROM queue_jobs WHERE queue = ? AND status = ? FOR UPDATE`,
				queueName, jobStatusFailed,
			)
		} else {
			rows, err = tx.QueryContext(
				ctx,
				`SELECT id FROM queue_jobs WHERE queue = ? AND status = ? AND id = ? FOR UPDATE`,
				queueName, jobStatusFailed, id,
			)
		}

		if err != nil {
			return err
		}

		ids := make([]string, 0)

		for rows.Next() {
			var jobID string
			if scanErr := rows.Scan(&jobID); scanErr != nil {
				_ = rows.Close()
				return scanErr
			}

			ids = append(ids, jobID)
		}

		closeErr := rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		if closeErr != nil {
			return closeErr
		}

		if len(ids) == 0 {
			return nil
		}

		placeholders := inPlaceholders(len(ids))
		args := stringArgs(ids)

		if _, err := tx.ExecContext(ctx, `DELETE FROM queue_locks WHERE job_id IN (`+placeholders+`)`, args...); err != nil {
			return err
		}

		result, err := tx.ExecContext(ctx, `DELETE FROM queue_jobs WHERE id IN (`+placeholders+`)`, args...)
		if err != nil {
			return err
		}

		affected, err = result.RowsAffected()

		return err
	})

	return int(affected), err
}

func withTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}

func queryStringColumn(ctx context.Context, db *sql.DB, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	values := make([]string, 0)

	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}

		values = append(values, value)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return values, nil
}

func inPlaceholders(count int) string {
	if count <= 0 {
		return ""
	}

	return strings.Repeat("?,", count-1) + "?"
}

func stringArgs(values []string) []any {
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}

	return args
}

func nullableTime(value *time.Time) sql.NullTime {
	if value == nil {
		return sql.NullTime{}
	}

	return sql.NullTime{Time: *value, Valid: true}
}

func chooseJobID(taskID string) string {
	if taskID != "" {
		return taskID
	}

	return uuid.NewString()
}

func dispatchLocks(jobID, queueName, jobType string, payload []byte, options queue.DispatchOptions, now time.Time) []databaseLock {
	locks := make([]databaseLock, 0, 2)
	if options.TaskID != "" {
		locks = append(locks, databaseLock{LockKey: hashLockKey("task", []byte(options.TaskID)), JobID: jobID})
	}

	if options.UniqueFor > 0 {
		expiresAt := now.Add(options.UniqueFor)
		locks = append(locks, databaseLock{
			LockKey: hashLockKey("unique", append([]byte(queueName+"\x00"+jobType+"\x00"), payload...)),
			JobID:   jobID, ExpiresAt: &expiresAt,
		})
	}

	return locks
}

func hashLockKey(prefix string, value []byte) string {
	sum := sha256.Sum256(value)
	return prefix + ":" + hex.EncodeToString(sum[:])
}

func durationSeconds(duration time.Duration) int {
	if duration <= 0 {
		return 0
	}

	seconds := int(duration / time.Second)
	if seconds == 0 {
		return 1
	}

	return seconds
}

func weightedQueueNames(queues map[string]int) []string {
	names := make([]string, 0, len(queues))
	for name := range queues {
		names = append(names, name)
	}

	sort.Strings(names)

	weighted := make([]string, 0)

	for _, name := range names {
		for range max(queues[name], 0) {
			weighted = append(weighted, name)
		}
	}

	return weighted
}

func uniqueQueueNames(queues map[string]int) []string {
	names := make([]string, 0, len(queues))
	for name, weight := range queues {
		if weight > 0 {
			names = append(names, name)
		}
	}

	sort.Strings(names)

	return names
}

func retryDelay(attempt int) time.Duration {
	exponent := min(max(attempt-1, 0), 12)
	delay := time.Second * time.Duration(1<<exponent)

	return min(delay, time.Hour)
}

func isDuplicateKey(err error) bool {
	var mysqlErr *mysqldriver.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
