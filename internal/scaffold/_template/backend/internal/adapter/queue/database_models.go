package queueinfra

import "time"

type databaseJob struct {
	ID             string
	Queue          string
	Type           string
	Payload        []byte
	Status         string
	Attempts       int
	MaxRetry       int
	TimeoutSeconds int
	RetentionSecs  int
	AvailableAt    time.Time
	LeaseToken     *string
	LeasedUntil    *time.Time
	LastError      *string
	LastFailedAt   *time.Time
	CompletedAt    *time.Time
	ExpiresAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type databaseLock struct {
	LockKey   string
	JobID     string
	ExpiresAt *time.Time
	CreatedAt time.Time
}
