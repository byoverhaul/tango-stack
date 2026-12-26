package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"__TANGO_MODULE__/internal/user"
)

type userServiceListSpy struct {
	opts   user.ListOptions
	result user.ListResult
}

func (*userServiceListSpy) Create(context.Context, *user.User) error { return nil }
func (s *userServiceListSpy) List(_ context.Context, opts user.ListOptions) (user.ListResult, error) {
	s.opts = opts
	return s.result, nil
}
func (*userServiceListSpy) GetByID(context.Context, int) (*user.User, error)         { return nil, nil }
func (*userServiceListSpy) UpdateProfile(_ context.Context, id int, username, email string) (*user.User, error) {
	return &user.User{ID: id, Username: username, Email: email}, nil
}
func (*userServiceListSpy) ChangePassword(context.Context, int, string, string) error {
	return nil
}
func (*userServiceListSpy) ChangeRole(context.Context, int, int, string) error { return nil }
func (*userServiceListSpy) Delete(context.Context, int, int) error             { return nil }
func (*userServiceListSpy) DeleteSelf(context.Context, int, string) error      { return nil }

func TestGetUsersPaginationModesAndValidation(t *testing.T) {
	total := int64(42)
	nextID := 20

	tests := []struct {
		name          string
		url           string
		result        user.ListResult
		wantStatus    int
		wantPage      int
		wantAfterID   *int
		wantInclude   bool
		wantHasTotal  bool
		wantHasPage   bool
		wantHasNextID bool
	}{
		{
			name:         "default first page includes total",
			url:          "/api/users",
			result:       user.ListResult{Users: []*user.User{{ID: 1, Username: "alice", Email: "a@example.com", Role: user.RoleUser}}, Total: &total},
			wantStatus:   http.StatusOK,
			wantPage:     1,
			wantInclude:  true,
			wantHasTotal: true,
			wantHasPage:  true,
		},
		{
			name:        "page 2 omits total by default",
			url:         "/api/users?page=2&limit=10",
			result:      user.ListResult{Users: []*user.User{{ID: 11, Username: "bob", Email: "b@example.com", Role: user.RoleUser}}},
			wantStatus:  http.StatusOK,
			wantPage:    2,
			wantHasPage: true,
		},
		{
			name:         "page 2 with include_total true",
			url:          "/api/users?page=2&include_total=true",
			result:       user.ListResult{Users: []*user.User{}, Total: &total},
			wantStatus:   http.StatusOK,
			wantPage:     2,
			wantInclude:  true,
			wantHasTotal: true,
			wantHasPage:  true,
		},
		{
			name:        "page 1 with include_total false",
			url:         "/api/users?page=1&include_total=false",
			result:      user.ListResult{Users: []*user.User{}},
			wantStatus:  http.StatusOK,
			wantPage:    1,
			wantHasPage: true,
		},
		{
			name:          "cursor pagination returns next_after_id and omits total",
			url:           "/api/users?after_id=0&limit=20",
			result:        user.ListResult{Users: []*user.User{{ID: 20, Username: "carol", Email: "c@example.com", Role: user.RoleUser}}, NextAfterID: &nextID},
			wantStatus:    http.StatusOK,
			wantAfterID:   intPtr(0),
			wantHasNextID: true,
		},
		{
			name:          "cursor pagination with include_total true",
			url:           "/api/users?after_id=20&include_total=true",
			result:        user.ListResult{Users: []*user.User{}, Total: &total},
			wantStatus:    http.StatusOK,
			wantAfterID:   intPtr(20),
			wantInclude:   true,
			wantHasTotal:  true,
			wantHasNextID: false,
		},
		{
			name:       "combining after_id and page is rejected",
			url:        "/api/users?after_id=10&page=2",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "negative after_id is rejected",
			url:        "/api/users?after_id=-1",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid include_total is rejected",
			url:        "/api/users?include_total=maybe",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spy := &userServiceListSpy{result: test.result}
			userHandler := NewUserHandler(spy, authServiceFake{}, CookieConfig{}, slog.New(slog.NewTextHandler(io.Discard, nil)))

			recorder := httptest.NewRecorder()
			userHandler.GetUsers(recorder, httptest.NewRequest(http.MethodGet, test.url, nil))

			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantStatus)
			}

			if test.wantStatus != http.StatusOK {
				return
			}

			if spy.opts.Page != test.wantPage || spy.opts.IncludeTotal != test.wantInclude {
				t.Fatalf("opts = %+v, want page=%d include_total=%t", spy.opts, test.wantPage, test.wantInclude)
			}

			if (spy.opts.AfterID == nil) != (test.wantAfterID == nil) ||
				(spy.opts.AfterID != nil && *spy.opts.AfterID != *test.wantAfterID) {
				t.Fatalf("after_id = %v, want %v", spy.opts.AfterID, test.wantAfterID)
			}

			var body map[string]any
			if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}

			if _, hasTotal := body["total"]; hasTotal != test.wantHasTotal {
				t.Fatalf("has total = %t, want %t (body=%+v)", hasTotal, test.wantHasTotal, body)
			}

			if _, hasPage := body["page"]; hasPage != test.wantHasPage {
				t.Fatalf("has page = %t, want %t (body=%+v)", hasPage, test.wantHasPage, body)
			}

			if _, hasNext := body["next_after_id"]; hasNext != test.wantHasNextID {
				t.Fatalf("has next_after_id = %t, want %t (body=%+v)", hasNext, test.wantHasNextID, body)
			}
		})
	}
}

func intPtr(value int) *int { return &value }
