package bootstrap

import (
	"database/sql"

	"__TANGO_MODULE__/internal/adapter/mysql/identity"
)

func identityRepository(db *sql.DB) *identity.UserRepository {
	return identity.NewUserRepository(db)
}
