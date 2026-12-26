package password

import (
	"context"
	"runtime"

	"golang.org/x/crypto/bcrypt"
)

const DefaultCost = 12

type Bcrypt struct {
	sem  chan struct{}
	cost int
}

func NewBcrypt(maxConcurrent int) *Bcrypt {
	return NewBcryptWithCost(maxConcurrent, DefaultCost)
}

func NewBcryptWithCost(maxConcurrent, cost int) *Bcrypt {
	if maxConcurrent <= 0 {
		maxConcurrent = runtime.GOMAXPROCS(0)
	}

	if maxConcurrent < 1 {
		maxConcurrent = 1
	}

	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = DefaultCost
	}

	return &Bcrypt{
		sem:  make(chan struct{}, maxConcurrent),
		cost: cost,
	}
}

func (b Bcrypt) Hash(ctx context.Context, password string) (string, error) {
	release, err := b.acquire(ctx)
	if err != nil {
		return "", err
	}
	defer release()

	cost := b.cost
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = DefaultCost
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}

	return string(hashed), nil
}

func (b Bcrypt) Compare(ctx context.Context, hashedPassword, plainPassword string) error {
	release, err := b.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()

	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plainPassword))
}

func (b Bcrypt) acquire(ctx context.Context) (func(), error) {
	if b.sem == nil {
		return func() {}, nil
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	select {
	case b.sem <- struct{}{}:
		return func() { <-b.sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
