package password

import (
	"runtime"

	"golang.org/x/crypto/bcrypt"
)

type Bcrypt struct {
	sem chan struct{}
}

func NewBcrypt(maxConcurrent int) *Bcrypt {
	if maxConcurrent <= 0 {
		maxConcurrent = runtime.GOMAXPROCS(0)
	}

	if maxConcurrent < 1 {
		maxConcurrent = 1
	}

	return &Bcrypt{sem: make(chan struct{}, maxConcurrent)}
}

func (b Bcrypt) Hash(password string) (string, error) {
	release := b.acquire()
	defer release()

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashed), nil
}

func (b Bcrypt) Compare(hashedPassword, plainPassword string) error {
	release := b.acquire()
	defer release()

	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plainPassword))
}

func (b Bcrypt) acquire() func() {
	if b.sem == nil {
		return func() {}
	}

	b.sem <- struct{}{}

	return func() { <-b.sem }
}
