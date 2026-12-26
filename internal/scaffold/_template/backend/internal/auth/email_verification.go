package auth

import (
	"time"

	"__TANGO_MODULE__/internal/user"
)

type EmailVerificationToken struct {
	ID        int
	UserID    int
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
}

type EmailVerificationResult struct {
	User              *user.User
	FirstVerification bool
}

type VerificationRolePolicy func(user.User, int64) (user.Role, error)
