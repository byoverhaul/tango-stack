package dto

type UserResponse struct {
	ID            int    `json:"id"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	Role          string `json:"role"`
	EmailVerified bool   `json:"email_verified"`
	PendingEmail  string `json:"pending_email,omitempty"`
}

type UserSummary struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

type UserListResponse struct {
	Data        []UserSummary `json:"data"`
	Page        int           `json:"page,omitempty"`
	Limit       int           `json:"limit"`
	Total       *int64        `json:"total,omitempty"`
	NextAfterID *int          `json:"next_after_id,omitempty"`
}
