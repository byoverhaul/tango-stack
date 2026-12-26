package queueinfra

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"__TANGO_MODULE__/internal/queue"
)

func TestWeightedQueueNamesAreStable(t *testing.T) {
	got := weightedQueueNames(map[string]int{"maintenance": 1, "default": 3, "ignored": 0})

	want := []string{"default", "default", "default", "maintenance"}
	if len(got) != len(want) {
		t.Fatalf("weighted queues = %v, want %v", got, want)
	}

	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("weighted queues = %v, want %v", got, want)
		}
	}
}

func TestRunHandlerConvertsPanicToError(t *testing.T) {
	err := runHandler(func(context.Context, json.RawMessage) error {
		panic("boom")
	}, context.Background(), nil)
	if err == nil {
		t.Fatal("expected panic to become an error")
	}
}

func TestRetryDelayUsesCappedExponentialBackoff(t *testing.T) {
	if got := retryDelay(1); got != time.Second {
		t.Fatalf("first retry delay = %s, want 1s", got)
	}

	if got := retryDelay(100); got != time.Hour {
		t.Fatalf("capped retry delay = %s, want 1h", got)
	}
}

func TestIsDuplicateKeyRecognizesMySQLErrors(t *testing.T) {
	if !isDuplicateKey(&mysqldriver.MySQLError{Number: 1062}) {
		t.Fatal("duplicate MySQL error 1062 was not classified as duplicate")
	}

	if isDuplicateKey(&mysqldriver.MySQLError{Number: 1048}) {
		t.Fatal("non-duplicate MySQL error was classified as duplicate")
	}
}

func TestInPlaceholders(t *testing.T) {
	if got := inPlaceholders(0); got != "" {
		t.Fatalf("inPlaceholders(0) = %q, want empty", got)
	}

	if got := inPlaceholders(1); got != "?" {
		t.Fatalf("inPlaceholders(1) = %q, want ?", got)
	}

	if got := inPlaceholders(3); got != "?,?,?" {
		t.Fatalf("inPlaceholders(3) = %q, want ?,?,?", got)
	}
}

func TestDispatchLocksPreserveTaskAndUniqueSemantics(t *testing.T) {
	options := queue.DispatchOptions{TaskID: "scheduled-task", UniqueFor: time.Minute}
	now := time.Now()
	first := dispatchLocks("job-one", "default", "demo", []byte(`{"message":"hello"}`), options, now)
	second := dispatchLocks("job-two", "default", "demo", []byte(`{"message":"hello"}`), options, now)

	if len(first) != 2 || len(second) != 2 {
		t.Fatalf("locks = %d and %d, want 2 each", len(first), len(second))
	}

	if first[0].LockKey != second[0].LockKey || first[1].LockKey != second[1].LockKey {
		t.Fatal("equivalent jobs produced different lock keys")
	}

	if first[0].ExpiresAt != nil {
		t.Fatal("task ID lock must not expire while the job exists")
	}

	if first[1].ExpiresAt == nil {
		t.Fatal("unique lock must expire")
	}
}

func TestUniqueQueueNamesExcludesNonPositiveWeights(t *testing.T) {
	got := uniqueQueueNames(map[string]int{"mail": 2, "default": 3, "disabled": 0, "negative": -1})

	want := []string{"default", "mail"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("unique queues = %v, want %v", got, want)
	}
}
