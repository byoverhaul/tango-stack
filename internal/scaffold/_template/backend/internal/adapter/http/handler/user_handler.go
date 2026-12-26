package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	dto "__TANGO_MODULE__/internal/adapter/http/dto/user"
	"__TANGO_MODULE__/internal/user"
)

type UserService interface {
	Create(context.Context, *user.User) error
	List(context.Context, user.ListOptions) (user.ListResult, error)
	GetByID(context.Context, int) (*user.User, error)
	UpdateProfile(context.Context, int, string, string) error
	ChangePassword(context.Context, int, string, string) error
	ChangeRole(context.Context, int, int, string) error
	Delete(context.Context, int, int) error
	DeleteSelf(context.Context, int, string) error
}

type VerificationSender interface {
	SendVerificationForUser(context.Context, int) error
}

type UserHandler struct {
	users        UserService
	verification VerificationSender
	cookies      CookieConfig
	logger       *slog.Logger
}

func NewUserHandler(service UserService, verification VerificationSender, cookies CookieConfig, logger *slog.Logger) *UserHandler {
	return &UserHandler{users: service, verification: verification, cookies: cookies, logger: logger}
}

func (h *UserHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	rawPage := query.Get("page")

	rawAfterID := query.Get("after_id")
	if rawPage != "" && rawAfterID != "" {
		writeError(w, http.StatusBadRequest, "after_id and page cannot be combined")
		return
	}

	limit, ok := parsePositiveQuery(w, r, "limit", user.DefaultLimit)
	if !ok {
		return
	}

	if limit > user.MaxLimit {
		writeError(w, http.StatusBadRequest, "limit must not exceed 100")
		return
	}

	opts := user.ListOptions{Limit: limit}

	if rawAfterID != "" {
		afterID, parseErr := strconv.Atoi(rawAfterID)
		if parseErr != nil || afterID < 0 {
			writeError(w, http.StatusBadRequest, "after_id must be a non-negative integer")
			return
		}

		opts.AfterID = &afterID
	} else {
		page, pageOK := parsePositiveQuery(w, r, "page", user.DefaultPage)
		if !pageOK {
			return
		}

		opts.Page = page
	}

	includeTotal, ok := parseOptionalBoolQuery(w, r, "include_total", opts.AfterID == nil && opts.Page == user.DefaultPage)
	if !ok {
		return
	}

	opts.IncludeTotal = includeTotal

	result, err := h.users.List(r.Context(), opts)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "get users failed", "error", err)
		writeDomainError(w, err)

		return
	}

	response := make([]dto.UserSummary, 0, len(result.Users))
	for _, account := range result.Users {
		response = append(response, dto.UserSummary{
			ID: account.ID, Username: account.Username, Email: account.Email, Role: string(account.Role),
		})
	}

	writeJSON(w, http.StatusOK, dto.UserListResponse{
		Data:        response,
		Page:        opts.Page,
		Limit:       limit,
		Total:       result.Total,
		NextAfterID: result.NextAfterID,
	})
}

func parseOptionalBoolQuery(w http.ResponseWriter, r *http.Request, name string, fallback bool) (bool, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, true
	}

	value, err := strconv.ParseBool(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, name+" must be a boolean")
		return false, false
	}

	return value, true
}

func parsePositiveQuery(w http.ResponseWriter, r *http.Request, name string, fallback int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, true
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		writeError(w, http.StatusBadRequest, name+" must be a positive integer")
		return 0, false
	}

	return value, true
}

func (h *UserHandler) GetUserByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	account, err := h.users.GetByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toUserResponse(account))
}

func (h *UserHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	account := user.User{Username: req.Username, Email: req.Email, Password: req.Password}
	if err := h.users.Create(r.Context(), &account); err != nil {
		writeDomainError(w, err)
		return
	}

	if err := h.verification.SendVerificationForUser(r.Context(), account.ID); err != nil {
		h.logger.WarnContext(r.Context(), "send verification failed", "user_id", account.ID, "error", err)
	}

	writeJSON(w, http.StatusCreated, toUserResponse(&account))
}

func (h *UserHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	var req dto.UpdateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	current, err := h.users.GetByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	username, email := profileValues(req, current)
	if err := h.users.UpdateProfile(r.Context(), id, username, email); err != nil {
		writeDomainError(w, err)
		return
	}

	if err := h.verification.SendVerificationForUser(r.Context(), id); err != nil {
		h.logger.WarnContext(r.Context(), "send verification failed", "user_id", id, "error", err)
	}

	updated, err := h.users.GetByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toUserResponse(updated))
}

func (h *UserHandler) UpdateSelf(w http.ResponseWriter, r *http.Request) {
	account, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req dto.UpdateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	username, email := profileValues(req, account)
	if err := h.users.UpdateProfile(r.Context(), account.ID, username, email); err != nil {
		writeDomainError(w, err)
		return
	}

	if err := h.verification.SendVerificationForUser(r.Context(), account.ID); err != nil {
		h.logger.WarnContext(r.Context(), "send verification failed", "user_id", account.ID, "error", err)
	}

	updated, err := h.users.GetByID(r.Context(), account.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toUserResponse(updated))
}

func (h *UserHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	account, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req dto.ChangePasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	if err := h.users.ChangePassword(r.Context(), account.ID, req.CurrentPassword, req.NewPassword); err != nil {
		writeDomainError(w, err)
		return
	}

	clearSessionCookies(w, h.cookies)
	writeJSON(w, http.StatusOK, map[string]string{"message": "password changed; sign in again"})
}

func (h *UserHandler) ChangeRole(w http.ResponseWriter, r *http.Request) {
	actor, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	targetID, ok := parseID(w, r)
	if !ok {
		return
	}

	var req dto.ChangeRoleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	if err := h.users.ChangeRole(r.Context(), actor.ID, targetID, req.Role); err != nil {
		writeDomainError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "role changed"})
}

func (h *UserHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	targetID, ok := parseID(w, r)
	if !ok {
		return
	}

	if err := h.users.Delete(r.Context(), actor.ID, targetID); err != nil {
		writeDomainError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *UserHandler) DeleteSelf(w http.ResponseWriter, r *http.Request) {
	account, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req dto.DeleteSelfRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBindError(w, err)
		return
	}

	if err := h.users.DeleteSelf(r.Context(), account.ID, req.CurrentPassword); err != nil {
		writeDomainError(w, err)
		return
	}

	clearSessionCookies(w, h.cookies)
	w.WriteHeader(http.StatusNoContent)
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid user id")
		return 0, false
	}

	return id, true
}

func toUserResponse(account *user.User) dto.UserResponse {
	return dto.UserResponse{
		ID: account.ID, Username: account.Username, Email: account.Email, Role: string(account.Role),
		EmailVerified: account.EmailVerified(), PendingEmail: account.PendingEmail,
	}
}

func profileValues(req dto.UpdateUserRequest, account *user.User) (string, string) {
	username, email := account.Username, account.Email
	if req.Username != nil {
		username = *req.Username
	}

	if req.Email != nil {
		email = *req.Email
	}

	return username, email
}
