package password

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestBcryptRoundTrip(t *testing.T) {
	hasher := NewBcrypt(0)
	if got, want := cap(hasher.sem), max(1, runtime.GOMAXPROCS(0)); got != want {
		t.Fatalf("semaphore capacity = %d, want %d", got, want)
	}

	if hasher.cost != DefaultCost {
		t.Fatalf("default cost = %d, want %d", hasher.cost, DefaultCost)
	}

	ctx := context.Background()

	hash, err := hasher.Hash(ctx, "secret")
	if err != nil {
		t.Fatal(err)
	}

	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatal(err)
	}

	if cost != DefaultCost {
		t.Fatalf("hash cost = %d, want %d", cost, DefaultCost)
	}

	if err := hasher.Compare(ctx, hash, "secret"); err != nil {
		t.Fatal(err)
	}

	if err := hasher.Compare(ctx, hash, "wrong"); err == nil {
		t.Fatal("expected comparison failure")
	}
}

func TestBcryptSemaphoreBoundsConcurrency(t *testing.T) {
	hasher := NewBcryptWithCost(1, bcrypt.MinCost)
	ctx := context.Background()

	hash, err := hasher.Hash(ctx, "secret")
	if err != nil {
		t.Fatal(err)
	}

	hasher.sem <- struct{}{}

	done := make(chan error, 1)

	go func() {
		done <- hasher.Compare(ctx, hash, "secret")
	}()

	select {
	case err := <-done:
		t.Fatalf("compare completed while semaphore was full: %v", err)
	case <-time.After(25 * time.Millisecond):
	}

	<-hasher.sem

	if err := <-done; err != nil {
		t.Fatalf("compare after release failed: %v", err)
	}

	if got := len(hasher.sem); got != 0 {
		t.Fatalf("semaphore leak: len = %d, want 0", got)
	}
}

func TestBcryptAbortsWhenContextCanceledWhileWaiting(t *testing.T) {
	hasher := NewBcryptWithCost(1, bcrypt.MinCost)
	hasher.sem <- struct{}{}

	defer func() { <-hasher.sem }()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	if _, err := hasher.Hash(ctx, "secret"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Hash error = %v, want DeadlineExceeded", err)
	}

	if err := hasher.Compare(ctx, "unused", "secret"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Compare error = %v, want DeadlineExceeded", err)
	}
}

func TestBcryptConcurrentCallsReleaseSlots(t *testing.T) {
	hasher := NewBcryptWithCost(2, bcrypt.MinCost)
	ctx := context.Background()

	hash, err := hasher.Hash(ctx, "secret")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if compareErr := hasher.Compare(ctx, hash, "secret"); compareErr != nil {
				t.Errorf("compare failed: %v", compareErr)
			}
		}()
	}

	wg.Wait()

	if got := len(hasher.sem); got != 0 {
		t.Fatalf("semaphore leak: len = %d, want 0", got)
	}
}
