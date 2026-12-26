package identity

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"__TANGO_MODULE__/internal/user"
)

type rowScanner interface {
	Scan(dest ...any) error
}

func fromUser(account *user.User) userModel {
	return userModel{
		ID: account.ID, Username: account.Username, Email: account.Email, Password: account.Password, Role: account.Role,
		EmailVerifiedAt: account.EmailVerifiedAt, PendingEmail: account.PendingEmail, TokenVersion: account.TokenVersion,
	}
}

func toUser(record userModel) *user.User {
	return &user.User{
		ID: record.ID, Username: record.Username, Email: record.Email, Password: record.Password, Role: record.Role,
		EmailVerifiedAt: record.EmailVerifiedAt, PendingEmail: record.PendingEmail, TokenVersion: record.TokenVersion,
	}
}

func scanUser(scanner rowScanner) (userModel, error) {
	var (
		record          userModel
		role            string
		emailVerifiedAt sql.NullTime
	)

	if err := scanner.Scan(
		&record.ID, &record.Username, &record.Email, &record.Password,
		&role, &emailVerifiedAt, &record.PendingEmail, &record.TokenVersion,
	); err != nil {
		return userModel{}, err
	}

	record.Role = user.Role(role)

	if emailVerifiedAt.Valid {
		verified := emailVerifiedAt.Time
		record.EmailVerifiedAt = &verified
	}

	return record, nil
}

func nullableTime(value *time.Time) sql.NullTime {
	if value == nil {
		return sql.NullTime{}
	}

	return sql.NullTime{Time: *value, Valid: true}
}

func mapUserNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return user.ErrNotFound
	}

	return err
}

func mapWriteError(err error) error {
	var mysqlErr *mysqldriver.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		if strings.Contains(mysqlErr.Message, "username") {
			return user.ErrDuplicateUsername
		}

		return user.ErrDuplicateEmail
	}

	return err
}

func requireAffected(result sql.Result, err error) error {
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected == 0 {
		return user.ErrNotFound
	}

	return nil
}

var ErrNotFound = errors.New("record not found")
