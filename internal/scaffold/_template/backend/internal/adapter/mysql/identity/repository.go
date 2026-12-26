package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"

	mysqladapter "__TANGO_MODULE__/internal/adapter/mysql"
	"__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/user"
)

const userSelectColumns = `id, username, email, password, role, email_verified_at, pending_email, token_version`

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(ctx context.Context, account *user.User) error {
	return r.createUser(ctx, account)
}

func (r *UserRepository) RegisterUser(
	ctx context.Context,
	account *user.User,
	token *auth.EmailVerificationToken,
	dispatch func(context.Context) error,
) error {
	return withTx(ctx, r.db, &sql.TxOptions{Isolation: sql.LevelReadCommitted}, func(tx *sql.Tx) error {
		var pending int64
		if err := tx.QueryRowContext(
			ctx,
			`SELECT COUNT(*) FROM users WHERE pending_email_unique = ? FOR UPDATE`,
			account.Email,
		).Scan(&pending); err != nil {
			return err
		}

		if pending > 0 {
			return user.ErrDuplicateEmail
		}

		userID, err := insertUser(ctx, tx, fromUser(account))
		if err != nil {
			return mapWriteError(err)
		}

		account.ID = userID
		token.UserID = userID

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO email_verification_tokens (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
			token.UserID, token.TokenHash, token.ExpiresAt,
		); err != nil {
			return err
		}

		if dispatch != nil {
			if err := dispatch(mysqladapter.WithTx(ctx, tx)); err != nil {
				return err
			}
		}

		return nil
	})
}

func (r *UserRepository) createUser(ctx context.Context, account *user.User) error {
	return withTx(ctx, r.db, &sql.TxOptions{Isolation: sql.LevelReadCommitted}, func(tx *sql.Tx) error {
		var pending int64
		if err := tx.QueryRowContext(
			ctx,
			`SELECT COUNT(*) FROM users WHERE pending_email_unique = ? FOR UPDATE`,
			account.Email,
		).Scan(&pending); err != nil {
			return err
		}

		if pending > 0 {
			return user.ErrDuplicateEmail
		}

		userID, err := insertUser(ctx, tx, fromUser(account))
		if err != nil {
			return mapWriteError(err)
		}

		account.ID = userID

		return nil
	})
}

func insertUser(ctx context.Context, tx *sql.Tx, model userModel) (int, error) {
	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO users (username, email, password, role, email_verified_at, pending_email, token_version)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		model.Username, model.Email, model.Password, string(model.Role),
		nullableTime(model.EmailVerifiedAt), model.PendingEmail, model.TokenVersion,
	)
	if err != nil {
		return 0, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

func (r *UserRepository) List(ctx context.Context, opts user.ListOptions) (user.ListResult, error) {
	var result user.ListResult

	if opts.IncludeTotal {
		var count int64
		if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
			return user.ListResult{}, err
		}

		result.Total = &count
	}

	var (
		rows *sql.Rows
		err  error
	)

	if opts.AfterID != nil {
		rows, err = r.db.QueryContext(
			ctx,
			`SELECT `+userSelectColumns+` FROM users WHERE id > ? ORDER BY id ASC LIMIT ?`,
			*opts.AfterID, opts.Limit+1,
		)
	} else {
		rows, err = r.db.QueryContext(
			ctx,
			`SELECT `+userSelectColumns+` FROM users ORDER BY id ASC LIMIT ? OFFSET ?`,
			opts.Limit, (opts.Page-1)*opts.Limit,
		)
	}

	if err != nil {
		return user.ListResult{}, err
	}

	defer func() { _ = rows.Close() }()

	records := make([]userModel, 0)

	for rows.Next() {
		record, scanErr := scanUser(rows)
		if scanErr != nil {
			return user.ListResult{}, scanErr
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return user.ListResult{}, err
	}

	if opts.AfterID != nil && len(records) > opts.Limit {
		records = records[:opts.Limit]
		nextID := records[len(records)-1].ID
		result.NextAfterID = &nextID
	}

	accounts := make([]*user.User, 0, len(records))
	for _, record := range records {
		accounts = append(accounts, toUser(record))
	}

	result.Users = accounts

	return result, nil
}

func (r *UserRepository) GetByID(ctx context.Context, id int) (*user.User, error) {
	return r.GetUserByID(ctx, id)
}

func (r *UserRepository) GetUserByID(ctx context.Context, id int) (*user.User, error) {
	record, err := scanUser(r.db.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ?`, id))
	if err != nil {
		return nil, mapUserNotFound(err)
	}

	return toUser(record), nil
}

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (*user.User, error) {
	record, err := scanUser(r.db.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE email = ?`, email))
	if err != nil {
		return nil, mapUserNotFound(err)
	}

	return toUser(record), nil
}

func (r *UserRepository) GetUserByEmailOrPending(ctx context.Context, email string) (*user.User, error) {
	record, err := scanUser(r.db.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE email = ?`, email))
	if err == nil {
		return toUser(record), nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	record, err = scanUser(r.db.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE pending_email_unique = ?`, email))
	if err != nil {
		return nil, mapUserNotFound(err)
	}

	return toUser(record), nil
}

func (r *UserRepository) CountAdmins(ctx context.Context) (int64, error) {
	var count int64

	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = ?`, string(user.RoleAdmin)).Scan(&count)

	return count, err
}

func (r *UserRepository) UpdateProfile(ctx context.Context, id int, username, email string) (*user.User, error) {
	var updated *user.User

	err := withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		record, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ? FOR UPDATE`, id))
		if err != nil {
			return mapUserNotFound(err)
		}

		pendingEmail := ""

		if email != record.Email {
			conflict, err := hasConflictingEmail(ctx, tx, email, id)
			if err != nil {
				return err
			}

			if conflict {
				return user.ErrDuplicateEmail
			}

			pendingEmail = email
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE users SET username = ?, pending_email = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
			username, pendingEmail, id,
		); err != nil {
			return mapWriteError(err)
		}

		record.Username = username
		record.PendingEmail = pendingEmail
		updated = toUser(record)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return updated, nil
}

func hasConflictingEmail(ctx context.Context, tx *sql.Tx, email string, excludeID int) (bool, error) {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE email = ? AND id <> ?`, email, excludeID).Scan(&count); err != nil {
		return false, err
	}

	if count > 0 {
		return true, nil
	}

	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE pending_email_unique = ? AND id <> ?`, email, excludeID).Scan(&count); err != nil {
		return false, err
	}

	return count > 0, nil
}

func (r *UserRepository) ChangePassword(ctx context.Context, id int, hashedPassword string) error {
	return withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(
			ctx,
			`UPDATE users SET password = ?, token_version = token_version + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
			hashedPassword, id,
		)
		if err := requireAffected(result, err); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, time.Now(), id)

		return err
	})
}

func (r *UserRepository) ChangeRole(ctx context.Context, actorID, targetID int, role user.Role) error {
	return withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		actor, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ? FOR UPDATE`, actorID))
		if err != nil {
			return mapUserNotFound(err)
		}

		if actor.Role != user.RoleAdmin {
			return user.ErrForbidden
		}

		target, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ? FOR UPDATE`, targetID))
		if err != nil {
			return mapUserNotFound(err)
		}

		if role == user.RoleAdmin && target.EmailVerifiedAt == nil {
			return user.ErrForbidden
		}

		if target.Role == user.RoleAdmin && role != user.RoleAdmin {
			admins, err := lockAdminCount(ctx, tx)
			if err != nil {
				return err
			}

			if admins <= 1 {
				return user.ErrLastAdmin
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE users SET role = ?, token_version = token_version + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
			string(role), targetID,
		); err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, time.Now(), targetID)

		return err
	})
}

func (r *UserRepository) Delete(ctx context.Context, id int) error {
	return withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		target, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ? FOR UPDATE`, id))
		if err != nil {
			return mapUserNotFound(err)
		}

		if target.Role == user.RoleAdmin {
			admins, err := lockAdminCount(ctx, tx)
			if err != nil {
				return err
			}

			if admins <= 1 {
				return user.ErrLastAdmin
			}
		}

		result, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)

		return requireAffected(result, err)
	})
}

func lockAdminCount(ctx context.Context, tx *sql.Tx) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM users WHERE role = ? FOR UPDATE`, string(user.RoleAdmin))
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()

	count := 0

	for rows.Next() {
		var adminID int
		if err := rows.Scan(&adminID); err != nil {
			return 0, err
		}

		count++
	}

	if err := rows.Err(); err != nil {
		return 0, err
	}

	return count, nil
}

func (r *UserRepository) CreateRefreshToken(ctx context.Context, token *auth.RefreshToken) error {
	result, err := r.db.ExecContext(
		ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
		token.UserID, token.TokenHash, token.ExpiresAt,
	)
	if err != nil {
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}

	token.ID = int(id)

	return nil
}

func (r *UserRepository) GetRefreshTokenByHash(ctx context.Context, tokenHash string) (*auth.RefreshToken, error) {
	var (
		record    refreshTokenModel
		revokedAt sql.NullTime
	)

	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, token_hash, expires_at, revoked_at, created_at, updated_at
		FROM refresh_tokens
		WHERE token_hash = ?`,
		tokenHash,
	).Scan(&record.ID, &record.UserID, &record.TokenHash, &record.ExpiresAt, &revokedAt, &record.CreatedAt, &record.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, auth.ErrUnauthorized
		}

		return nil, err
	}

	if revokedAt.Valid {
		revoked := revokedAt.Time
		record.RevokedAt = &revoked
	}

	return &auth.RefreshToken{
		ID: record.ID, UserID: record.UserID, TokenHash: record.TokenHash, ExpiresAt: record.ExpiresAt,
		RevokedAt: record.RevokedAt, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
	}, nil
}

func (r *UserRepository) RevokeRefreshTokenByHash(ctx context.Context, tokenHash string) error {
	result, err := r.db.ExecContext(
		ctx,
		`UPDATE refresh_tokens SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL`,
		time.Now(), tokenHash,
	)

	return requireAffected(result, err)
}

func (r *UserRepository) RevokeAllUserSessions(ctx context.Context, userID int) error {
	return withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE users SET token_version = token_version + 1, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
			userID,
		); err != nil {
			return err
		}

		_, err := tx.ExecContext(
			ctx,
			`UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`,
			time.Now(), userID,
		)

		return err
	})
}

func (r *UserRepository) RotateRefreshToken(ctx context.Context, currentHash string, replacement *auth.RefreshToken) error {
	return withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		now := time.Now()

		result, err := tx.ExecContext(
			ctx,
			`UPDATE refresh_tokens SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
			now, currentHash, now,
		)
		if err != nil {
			return err
		}

		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}

		if affected != 1 {
			return auth.ErrUnauthorized
		}

		insertResult, err := tx.ExecContext(
			ctx,
			`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
			replacement.UserID, replacement.TokenHash, replacement.ExpiresAt,
		)
		if err != nil {
			return err
		}

		id, err := insertResult.LastInsertId()
		if err != nil {
			return err
		}

		replacement.ID = int(id)

		return nil
	})
}

func (r *UserRepository) ReplaceEmailVerificationToken(ctx context.Context, token *auth.EmailVerificationToken) error {
	return withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM email_verification_tokens WHERE user_id = ?`, token.UserID); err != nil {
			return err
		}

		_, err := tx.ExecContext(
			ctx,
			`INSERT INTO email_verification_tokens (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
			token.UserID, token.TokenHash, token.ExpiresAt,
		)

		return err
	})
}

func (r *UserRepository) CanIssueEmailVerification(ctx context.Context, userID int, issuedAfter time.Time) (bool, error) {
	var count int64

	err := r.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM email_verification_tokens WHERE user_id = ? AND created_at > ?`,
		userID, issuedAfter,
	).Scan(&count)

	return count == 0, err
}

func (r *UserRepository) VerifyEmail(
	ctx context.Context,
	tokenHash string,
	now time.Time,
	rolePolicy auth.VerificationRolePolicy,
) (*auth.EmailVerificationResult, error) {
	var result *auth.EmailVerificationResult

	err := withTx(ctx, r.db, nil, func(tx *sql.Tx) error {
		var token emailVerificationTokenModel

		err := tx.QueryRowContext(
			ctx,
			`SELECT id, user_id, token_hash, expires_at, created_at
			FROM email_verification_tokens
			WHERE token_hash = ? AND expires_at > ?
			FOR UPDATE`,
			tokenHash, now,
		).Scan(&token.ID, &token.UserID, &token.TokenHash, &token.ExpiresAt, &token.CreatedAt)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return auth.ErrInvalidToken
			}

			return err
		}

		record, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ? FOR UPDATE`, token.UserID))
		if err != nil {
			return mapUserNotFound(err)
		}

		account := toUser(record)
		firstVerification := account.VerifyEmail(now)

		admins, err := lockAdminCount(ctx, tx)
		if err != nil {
			return err
		}

		if rolePolicy != nil {
			role, err := rolePolicy(*account, int64(admins))
			if err != nil {
				return err
			}

			if err := account.AssignRole(role); err != nil {
				return err
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE users
			SET email = ?, pending_email = ?, email_verified_at = ?, role = ?, token_version = ?, updated_at = CURRENT_TIMESTAMP
			WHERE id = ?`,
			account.Email, account.PendingEmail, nullableTime(account.EmailVerifiedAt),
			string(account.Role), account.TokenVersion, record.ID,
		); err != nil {
			return mapWriteError(err)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM email_verification_tokens WHERE user_id = ?`, record.ID); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, record.ID); err != nil {
			return err
		}

		updated, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE id = ?`, record.ID))
		if err != nil {
			return err
		}

		result = &auth.EmailVerificationResult{User: toUser(updated), FirstVerification: firstVerification}

		return nil
	})

	return result, err
}

const cleanupBatchSize = 5000

func (r *UserRepository) DeleteExpiredOrRevokedRefreshTokens(ctx context.Context, before time.Time) (int64, error) {
	expired, err := r.deleteRefreshTokenBatch(ctx, `DELETE FROM refresh_tokens WHERE expires_at < ? LIMIT ?`, before)
	if err != nil {
		return expired, err
	}

	revoked, err := r.deleteRefreshTokenBatch(ctx, `DELETE FROM refresh_tokens WHERE revoked_at IS NOT NULL AND revoked_at < ? LIMIT ?`, before)

	return expired + revoked, err
}

func (r *UserRepository) deleteRefreshTokenBatch(ctx context.Context, query string, before time.Time) (int64, error) {
	var total int64

	for {
		result, err := r.db.ExecContext(ctx, query, before, cleanupBatchSize)
		if err != nil {
			return total, err
		}

		affected, err := result.RowsAffected()
		if err != nil {
			return total, err
		}

		total += affected
		if affected < cleanupBatchSize {
			return total, nil
		}
	}
}

func withTx(ctx context.Context, db *sql.DB, opts *sql.TxOptions, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}

var (
	_ auth.UserStore              = (*UserRepository)(nil)
	_ auth.RefreshTokenRepository = (*UserRepository)(nil)
	_ auth.VerificationRepository = (*UserRepository)(nil)
	_ auth.MaintenanceRepository  = (*UserRepository)(nil)
	_ user.Repository             = (*UserRepository)(nil)
)
