package queueinfra

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

const reclaimBatchSize = 100

var reservableStatuses = [2]string{jobStatusPending, jobStatusRetry}

func reserveDatabaseJob(ctx context.Context, db *sql.DB, queueName string, now time.Time, reservation time.Duration) (*databaseJob, error) {
	var job databaseJob

	err := withTx(ctx, db, func(tx *sql.Tx) error {
		found, err := selectNextJobTx(ctx, tx, queueName, now, &job)
		if err != nil {
			return err
		}

		if !found {
			return sql.ErrNoRows
		}

		token := uuid.NewString()
		leasedUntil := now.Add(reservation)

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE queue_jobs SET status = ?, attempts = attempts + 1, lease_token = ?, leased_until = ? WHERE id = ?`,
			jobStatusActive, token, leasedUntil, job.ID,
		); err != nil {
			return err
		}

		job.Status = jobStatusActive
		job.Attempts++
		job.LeaseToken = &token
		job.LeasedUntil = &leasedUntil

		return nil
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	return &job, err
}

func selectNextJobTx(ctx context.Context, tx *sql.Tx, queueName string, now time.Time, job *databaseJob) (bool, error) {
	for _, status := range reservableStatuses {
		row := tx.QueryRowContext(
			ctx,
			`SELECT id, queue, type, payload, status, attempts, max_retry, timeout_seconds, retention_secs, available_at
			FROM queue_jobs
			WHERE queue = ? AND status = ? AND available_at <= ?
			ORDER BY available_at ASC, created_at ASC
			LIMIT 1
			FOR UPDATE SKIP LOCKED`,
			queueName, status, now,
		)

		err := row.Scan(
			&job.ID, &job.Queue, &job.Type, &job.Payload, &job.Status,
			&job.Attempts, &job.MaxRetry, &job.TimeoutSeconds, &job.RetentionSecs, &job.AvailableAt,
		)
		if err == nil {
			return true, nil
		}

		if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}

	return false, nil
}

func reclaimExpiredLeases(ctx context.Context, db *sql.DB, now time.Time) error {
	_, err := db.ExecContext(
		ctx,
		`UPDATE queue_jobs
		SET status = ?, available_at = ?, lease_token = NULL, leased_until = NULL
		WHERE status = ? AND leased_until <= ?
		LIMIT ?`,
		jobStatusRetry, now, jobStatusActive, now, reclaimBatchSize,
	)

	return err
}
