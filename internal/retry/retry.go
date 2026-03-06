package retry

import "time"

// Retrier executes a function with exponential backoff on failure.
type Retrier struct {
	MaxAttempts int
	BaseDelay   time.Duration
}

// New creates a Retrier with the given max attempts and a 1-second base delay.
// Guarantees at least 1 attempt.
func New(maxAttempts int) *Retrier {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	return &Retrier{MaxAttempts: maxAttempts, BaseDelay: time.Second}
}

// Do вызывает fn до MaxAttempts раз. При ошибке ждёт перед повтором:
//   попытка 0: BaseDelay * 1  (1с)
//   попытка 1: BaseDelay * 2  (2с)
//   попытка 2: BaseDelay * 4  (4с)
//   ...формула: BaseDelay * 2^attempt (экспоненциальный backoff)
// Возвращает nil при первом успехе, или последнюю ошибку.
func (r *Retrier) Do(fn func(attempt int) error) error {
	var lastErr error
	for i := 0; i < r.MaxAttempts; i++ {
		if err := fn(i); err != nil {
			lastErr = err
			// Экспоненциальный backoff: 1 << i = 2^i.
			time.Sleep(r.BaseDelay * (1 << i))
			continue
		}
		return nil
	}
	return lastErr
}
