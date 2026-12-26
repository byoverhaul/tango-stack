package identity

import (
	"time"

	"__TANGO_MODULE__/internal/user"
)

type userModel struct {
	ID              int
	Username        string
	Email           string
	Password        string
	Role            user.Role
	EmailVerifiedAt *time.Time
	PendingEmail    string
	TokenVersion    int
}
