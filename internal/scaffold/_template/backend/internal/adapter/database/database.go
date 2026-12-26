package database

import (
	"context"
	"database/sql"
	"log/slog"
	"strconv"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	mysqladapter "__TANGO_MODULE__/internal/adapter/mysql"
	"__TANGO_MODULE__/internal/config"
)

func Open(ctx context.Context, cfg config.DatabaseConfig, logger *slog.Logger) (*sql.DB, error) {
	dsn := mysqldriver.NewConfig()
	dsn.User = cfg.User
	dsn.Passwd = cfg.Password
	dsn.Net = "tcp"
	dsn.Addr = cfg.Host + ":" + strconv.Itoa(cfg.Port)
	dsn.DBName = cfg.Name
	dsn.ParseTime = true
	dsn.Collation = "utf8mb4_unicode_ci"
	dsn.Loc = time.UTC
	dsn.InterpolateParams = true
	dsn.RejectReadOnly = true
	dsn.Timeout = 5 * time.Second
	dsn.ReadTimeout = 10 * time.Second
	dsn.WriteTimeout = 10 * time.Second

	if cfg.TLS != "" && cfg.TLS != "false" {
		dsn.TLSConfig = cfg.TLS
	}

	pool := mysqladapter.PoolConfig{
		MaxOpenConns:    cfg.MaxOpenConns,
		MaxIdleConns:    cfg.MaxIdleConns,
		ConnMaxLifetime: cfg.ConnMaxLifetime,
		ConnMaxIdleTime: cfg.ConnMaxIdleTime,
	}

	return mysqladapter.Open(ctx, dsn.FormatDSN(), pool, logger)
}

func Close(db *sql.DB) error {
	return mysqladapter.Close(db)
}
