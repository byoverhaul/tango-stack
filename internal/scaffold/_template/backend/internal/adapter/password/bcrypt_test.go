package password

import (
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestBcryptRoundTrip(t *testing.T) {
	hasher := NewBcrypt(0)
	if got, want := cap(hasher.sem), max(1, runtime.GOMAXPROCS(0)); got != want {
		t.Fatalf("semaphore capacity = %d, want %d", got, want)
	}

	hash, err := hasher.Hash("secret")
	if err != nil {
		t.Fatal(err)
	}

	if err := hasher.Compare(hash, "secret"); err != nil {
		t.Fatal(err)
	}

	if err := hasher.Compare(hash, "wrong"); err == nil {
		t.Fatal("expected comparison failure")
	}
}

func TestBcryptSemaphoreBoundsConcurrency(t *testing.T) {
	hasher := NewBcrypt(1)

	hash, err := hasher.Hash("secret")
	if err != nil {
		t.Fatal(err)
	}

	hasher.sem <- struct{}{}

	done := make(chan error, 1)

	go func() {
		done <- hasher.Compare(hash, "secret")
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

func TestBcryptConcurrentCallsReleaseSlots(t *testing.T) {
	hasher := NewBcrypt(2)

	hash, err := hasher.Hash("secret")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if compareErr := hasher.Compare(hash, "secret"); compareErr != nil {
				t.Errorf("compare failed: %v", compareErr)
			}
		}()
	}

	wg.Wait()

	if got := len(hasher.sem); got != 0 {
		t.Fatalf("semaphore leak: len = %d, want 0", got)
	}
}
