package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	mysqladapter "__TANGO_MODULE__/internal/adapter/mysql"
	"__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("USER_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("USER_TEST_MYSQL_DSN is not set")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestUserSecurityUnicodeEmailLookups(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	suffix := uuid.NewString()
	account := &user.User{
		Username: "unicode_" + suffix[:8], Email: "\u1C89-" + suffix + "@example.com",
		PendingEmail: "\uA7CB-" + suffix + "@example.com", Password: "hashed", Role: user.RoleUser, TokenVersion: 1,
	}

	if err := repo.Create(ctx, account); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, account.ID) })

	got, err := repo.GetUserByEmail(ctx, user.NormalizeEmail(account.Email))
	if err != nil {
		t.Fatalf("find existing email: %v", err)
	}

	if got.ID != account.ID {
		t.Fatalf("user ID = %d, want %d", got.ID, account.ID)
	}

	got, err = repo.GetUserByEmailOrPending(ctx, user.NormalizeEmail(account.PendingEmail))
	if err != nil {
		t.Fatalf("find existing pending email: %v", err)
	}

	if got.ID != account.ID {
		t.Fatalf("pending email user ID = %d, want %d", got.ID, account.ID)
	}
}

func TestUserSecurityTransactions(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	suffix := uuid.NewString()

	t.Run("registration rolls back when verification dispatch fails", func(t *testing.T) {
		account := &user.User{
			Username: "rollback_" + suffix[:8], Email: fmt.Sprintf("rollback-%s@example.com", suffix),
			Password: "hashed", Role: user.RoleUser, TokenVersion: 1,
		}
		dispatchErr := errors.New("queue unavailable")

		err := repo.RegisterUser(ctx, account, &auth.EmailVerificationToken{
			TokenHash: "rollback-token-" + suffix, ExpiresAt: time.Now().Add(time.Hour),
		}, func(txCtx context.Context) error {
			if _, ok := mysqladapter.TxFromContext(txCtx); !ok {
				t.Error("expected RegisterUser dispatch context to carry active transaction")
			}

			return dispatchErr
		})
		if !errors.Is(err, dispatchErr) {
			t.Fatalf("registration error = %v", err)
		}

		if _, err := repo.GetUserByEmail(ctx, account.Email); !errors.Is(err, user.ErrNotFound) {
			t.Fatalf("rolled-back user lookup error = %v", err)
		}
	})

	adminEmail := fmt.Sprintf("admin-%s@example.com", suffix)
	admin := &user.User{Username: "admin_" + suffix[:8], Email: adminEmail, Password: "hashed", Role: user.RoleUser, TokenVersion: 1}

	member := &user.User{Username: "member_" + suffix[:8], Email: fmt.Sprintf("member-%s@example.com", suffix), Password: "hashed", Role: user.RoleUser, TokenVersion: 1}
	for _, account := range []*user.User{admin, member} {
		if err := repo.Create(ctx, account); err != nil {
			t.Fatal(err)
		}

		id := account.ID

		t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id) })
	}

	for _, test := range []struct {
		account   *user.User
		hash      string
		bootstrap string
	}{
		{admin, "admin-token-hash-" + suffix, adminEmail},
		{member, "member-token-hash-" + suffix, adminEmail},
	} {
		if err := repo.ReplaceEmailVerificationToken(ctx, &auth.EmailVerificationToken{
			UserID: test.account.ID, TokenHash: test.hash, ExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}

		result, err := repo.VerifyEmail(ctx, test.hash, time.Now(), func(account user.User, admins int64) (user.Role, error) {
			if account.Email == test.bootstrap && admins == 0 {
				return user.RoleAdmin, nil
			}

			return account.Role, nil
		})
		if err != nil {
			t.Fatal(err)
		}

		if !result.FirstVerification {
			t.Fatal("initial verification was not marked as first verification")
		}
	}

	verifiedAdmin, err := repo.GetByID(ctx, admin.ID)
	if err != nil {
		t.Fatal(err)
	}

	if verifiedAdmin.Role != user.RoleAdmin || !verifiedAdmin.EmailVerified() {
		t.Fatalf("admin = %+v", verifiedAdmin)
	}

	if _, err := repo.VerifyEmail(ctx, "admin-token-hash-"+suffix, time.Now(), nil); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("replayed verification error = %v", err)
	}

	pendingEmail := fmt.Sprintf("updated-%s@example.com", suffix)
	if _, err := repo.UpdateProfile(ctx, member.ID, member.Username, pendingEmail); err != nil {
		t.Fatal(err)
	}

	pendingHash := "pending-token-hash-" + suffix
	if err := repo.ReplaceEmailVerificationToken(ctx, &auth.EmailVerificationToken{
		UserID: member.ID, TokenHash: pendingHash, ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	pendingResult, err := repo.VerifyEmail(ctx, pendingHash, time.Now(), nil)
	if err != nil {
		t.Fatal(err)
	}

	if pendingResult.FirstVerification {
		t.Fatal("pending email verification was marked as first verification")
	}

	if err := repo.ChangeRole(ctx, admin.ID, member.ID, user.RoleAdmin); err != nil {
		t.Fatal(err)
	}

	if err := repo.ChangeRole(ctx, member.ID, admin.ID, user.RoleUser); err != nil {
		t.Fatal(err)
	}

	if err := repo.ChangeRole(ctx, admin.ID, member.ID, user.RoleUser); !errors.Is(err, user.ErrForbidden) {
		t.Fatalf("non-admin actor error = %v", err)
	}

	if err := repo.ChangeRole(ctx, member.ID, member.ID, user.RoleUser); !errors.Is(err, user.ErrLastAdmin) {
		t.Fatalf("last admin error = %v", err)
	}
}

func TestUserSecurityPendingEmailUsesIndex(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	suffix := uuid.NewString()
	pendingEmail := fmt.Sprintf("pending-%s@example.com", suffix)
	first := &user.User{
		Username: "idx1_" + suffix[:8], Email: fmt.Sprintf("idx1-%s@example.com", suffix),
		PendingEmail: pendingEmail, Password: "hashed", Role: user.RoleUser, TokenVersion: 1,
	}
	second := &user.User{
		Username: "idx2_" + suffix[:8], Email: fmt.Sprintf("idx2-%s@example.com", suffix),
		Password: "hashed", Role: user.RoleUser, TokenVersion: 1,
	}

	for _, account := range []*user.User{first, second} {
		if err := repo.Create(ctx, account); err != nil {
			t.Fatal(err)
		}

		id := account.ID

		t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id) })
	}

	queries := []struct {
		name string
		sql  string
		args []any
	}{
		{
			name: "locking pending email check",
			sql:  "EXPLAIN FORMAT=TRADITIONAL SELECT count(*) FROM users WHERE pending_email_unique = ? FOR UPDATE",
			args: []any{pendingEmail},
		},
		{
			name: "pending email lookup",
			sql:  "EXPLAIN FORMAT=TRADITIONAL SELECT * FROM users WHERE pending_email_unique = ? ORDER BY id LIMIT 1",
			args: []any{pendingEmail},
		},
		{
			name: "update profile pending email conflict check",
			sql:  "EXPLAIN FORMAT=TRADITIONAL SELECT count(*) FROM users WHERE pending_email_unique = ? AND id <> ?",
			args: []any{pendingEmail, second.ID},
		},
	}

	for _, query := range queries {
		t.Run(query.name, func(t *testing.T) {
			accessType, key := explainFirstRow(t, ctx, db, query.sql, query.args...)
			if key != "ux_users_pending_email" {
				t.Fatalf("EXPLAIN key = %q (type = %q), want ux_users_pending_email", key, accessType)
			}

			if accessType == "ALL" {
				t.Fatalf("EXPLAIN type = %q, must not full-scan", accessType)
			}
		})
	}

	t.Run("locking admin count uses role index", func(t *testing.T) {
		accessType, key := explainFirstRow(
			t, ctx, db,
			"EXPLAIN FORMAT=TRADITIONAL SELECT id FROM users WHERE role = ? FOR UPDATE",
			string(user.RoleAdmin),
		)
		if key != "idx_users_role" {
			t.Fatalf("EXPLAIN key = %q (type = %q), want idx_users_role", key, accessType)
		}

		if accessType == "ALL" {
			t.Fatalf("EXPLAIN type = %q, must not full-scan", accessType)
		}
	})

	err := repo.RegisterUser(ctx, &user.User{
		Username: "dup_" + suffix[:8], Email: pendingEmail, Password: "hashed", Role: user.RoleUser, TokenVersion: 1,
	}, &auth.EmailVerificationToken{
		TokenHash: "dup-token-" + suffix, ExpiresAt: time.Now().Add(time.Hour),
	}, nil)
	if !errors.Is(err, user.ErrDuplicateEmail) {
		t.Fatalf("register with existing pending email error = %v, want ErrDuplicateEmail", err)
	}

	if _, err := repo.UpdateProfile(ctx, second.ID, second.Username, pendingEmail); !errors.Is(err, user.ErrDuplicateEmail) {
		t.Fatalf("update profile to existing pending email error = %v, want ErrDuplicateEmail", err)
	}
}

func explainFirstRow(t *testing.T, ctx context.Context, db *sql.DB, query string, args ...any) (string, string) {
	t.Helper()

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()

	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}

	if !rows.Next() {
		t.Fatal("expected EXPLAIN row")
	}

	values := make([]sql.RawBytes, len(columns))
	dest := make([]any, len(columns))

	for i := range values {
		dest[i] = &values[i]
	}

	if err := rows.Scan(dest...); err != nil {
		t.Fatal(err)
	}

	var accessType, key string

	for i, name := range columns {
		switch name {
		case "type":
			accessType = string(values[i])
		case "key":
			if values[i] != nil {
				key = string(values[i])
			}
		}
	}

	return accessType, key
}

func TestUserSecurityCursorListPagination(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	suffix := uuid.NewString()
	created := make([]*user.User, 0, 3)

	for i := range 3 {
		account := &user.User{
			Username: fmt.Sprintf("cur%d_%s", i, suffix[:8]),
			Email:    fmt.Sprintf("cur%d-%s@example.com", i, suffix),
			Password: "hashed", Role: user.RoleUser, TokenVersion: 1,
		}
		if err := repo.Create(ctx, account); err != nil {
			t.Fatal(err)
		}

		created = append(created, account)

		id := account.ID

		t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id) })
	}

	afterStart := created[0].ID - 1

	firstPage, err := repo.List(ctx, user.ListOptions{AfterID: &afterStart, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}

	if len(firstPage.Users) != 2 || firstPage.Users[0].ID != created[0].ID || firstPage.Users[1].ID != created[1].ID {
		t.Fatalf("first cursor page = %+v", firstPage.Users)
	}

	if firstPage.Total != nil {
		t.Fatalf("expected nil total when IncludeTotal is false, got %d", *firstPage.Total)
	}

	if firstPage.NextAfterID == nil || *firstPage.NextAfterID != created[1].ID {
		t.Fatalf("next_after_id = %v, want %d", firstPage.NextAfterID, created[1].ID)
	}

	secondPage, err := repo.List(ctx, user.ListOptions{AfterID: firstPage.NextAfterID, Limit: 2, IncludeTotal: true})
	if err != nil {
		t.Fatal(err)
	}

	if len(secondPage.Users) == 0 || secondPage.Users[0].ID != created[2].ID {
		t.Fatalf("second cursor page = %+v", secondPage.Users)
	}

	if secondPage.Total == nil || *secondPage.Total < 3 {
		t.Fatalf("expected total >= 3 when IncludeTotal is true, got %v", secondPage.Total)
	}
}

func TestUserSecurityConcurrentRegistrationsDoNotDeadlock(t *testing.T) {
	db := openTestDB(t)
	repo := NewUserRepository(db)
	ctx := context.Background()
	suffix := uuid.NewString()

	const workers = 8

	start := make(chan struct{})
	errs := make(chan error, workers)
	ids := make(chan int, workers)

	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			<-start

			account := &user.User{
				Username: fmt.Sprintf("conc%d_%s", index, suffix[:8]),
				Email:    fmt.Sprintf("conc%d-%s@example.com", index, suffix),
				Password: "hashed", Role: user.RoleUser, TokenVersion: 1,
			}
			token := &auth.EmailVerificationToken{
				TokenHash: fmt.Sprintf("conc-token-%d-%s", index, suffix),
				ExpiresAt: time.Now().Add(time.Hour),
			}

			if regErr := repo.RegisterUser(ctx, account, token, nil); regErr != nil {
				errs <- regErr
				return
			}

			ids <- account.ID
		}(i)
	}

	close(start)
	wg.Wait()
	close(errs)
	close(ids)

	for id := range ids {
		userID := id

		t.Cleanup(func() { _, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID) })
	}

	for regErr := range errs {
		t.Fatalf("concurrent RegisterUser failed: %v", regErr)
	}
}
