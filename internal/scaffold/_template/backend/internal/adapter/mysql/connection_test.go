package mysqladapter

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"testing"
	"time"
)

type stubConnector struct{}

func (stubConnector) Connect(context.Context) (driver.Conn, error) { return stubConn{}, nil }
func (stubConnector) Driver() driver.Driver                        { return nil }

type stubConn struct{}

func (stubConn) Prepare(string) (driver.Stmt, error) { return nil, nil }
func (stubConn) Close() error                        { return nil }
func (stubConn) Begin() (driver.Tx, error)           { return nil, nil }

func TestConfigurePoolAppliesLimits(t *testing.T) {
	sqlDB := sql.OpenDB(stubConnector{})
	defer func() { _ = sqlDB.Close() }()

	configurePool(sqlDB, PoolConfig{
		MaxOpenConns:    20,
		MaxIdleConns:    20,
		ConnMaxLifetime: 5 * time.Minute,
		ConnMaxIdleTime: time.Minute,
	})

	if got := sqlDB.Stats().MaxOpenConnections; got != 20 {
		t.Fatalf("MaxOpenConnections = %d, want 20", got)
	}
}
