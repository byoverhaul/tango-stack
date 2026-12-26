package queueinfra

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

func reserveDatabaseJob(ctx context.Context, db *sql.DB, queueName string, now time.Time, reservation time.Duration) (*databaseJob, error) {
	var job databaseJob

	err := withTx(ctx, db, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(
			ctx,
			`SELECT id, queue, type, payload, status, attempts, max_retry, timeout_seconds, retention_secs, available_at
			FROM queue_jobs
			WHERE queue = ? AND ((status IN (?, ?) AND available_at <= ?) OR (status = ? AND leased_until <= ?))
			ORDER BY available_at ASC, created_at ASC
			LIMIT 1
			FOR UPDATE SKIP LOCKED`,
			queueName, jobStatusPending, jobStatusRetry, now, jobStatusActive, now,
		)
		if err := row.Scan(
			&job.ID, &job.Queue, &job.Type, &job.Payload, &job.Status,
			&job.Attempts, &job.MaxRetry, &job.TimeoutSeconds, &job.RetentionSecs, &job.AvailableAt,
		); err != nil {
			return err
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
