package mysqladapter

import (
	"context"
	"database/sql"
	"testing"
)

func TestTxContextRoundTrip(t *testing.T) {
	if tx, ok := TxFromContext(context.Background()); ok || tx != nil {
		t.Fatalf("expected no tx in empty context, got %v, %t", tx, ok)
	}

	sentinel := &sql.Tx{}
	ctx := WithTx(context.Background(), sentinel)

	got, ok := TxFromContext(ctx)
	if !ok || got != sentinel {
		t.Fatalf("TxFromContext() = (%v, %t), want sentinel", got, ok)
	}
}
