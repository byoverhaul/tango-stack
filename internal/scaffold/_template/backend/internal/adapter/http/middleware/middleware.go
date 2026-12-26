package middleware

import (
	"container/list"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	defaultMaxRateLimitEntries = 10000
	maxRequestIDLength         = 64
	maxSweepPerCall            = 64
)

func Chain(handler http.Handler, middlewares ...func(http.Handler) http.Handler) http.Handler {
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}

	return handler
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		header.Set("Cache-Control", "no-store")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
		header.Set("X-DNS-Prefetch-Control", "off")

		next.ServeHTTP(w, r)
	})
}

func CrossOriginProtection(allowedOrigin string) func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	if allowedOrigin != "" {
		_ = protection.AddTrustedOrigin(allowedOrigin)
	}

	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusForbidden, "cross-origin request rejected")
	}))

	return protection.Handler
}

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.ErrorContext(r.Context(), "http handler panic",
						"request_id", w.Header().Get("X-Request-ID"),
						"method", r.Method, "path", r.URL.Path, "panic", fmt.Sprint(recovered), "stack", string(debug.Stack()),
					)
					writeJSONError(w, http.StatusInternalServerError, "internal server error")
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := r.Header.Get("X-Request-ID")
			if !isValidRequestID(requestID) {
				requestID = uuid.NewString()
			}

			w.Header().Set("X-Request-ID", requestID)

			recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			started := time.Now()

			next.ServeHTTP(recorder, r)

			logger.InfoContext(r.Context(), "http request",
				"request_id", requestID, "method", r.Method, "path", r.URL.Path,
				"status", recorder.status, "duration", time.Since(started),
			)
		})
	}
}

func isValidRequestID(value string) bool {
	if value == "" || len(value) > maxRequestIDLength {
		return false
	}

	for i := range len(value) {
		c := value[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'

		if !isAlpha && !isDigit && c != '-' && c != '_' && c != '.' {
			return false
		}
	}

	return true
}

func RejectEncodedBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		encoding := strings.TrimSpace(r.Header.Get("Content-Encoding"))
		if encoding != "" && !strings.EqualFold(encoding, "identity") {
			writeJSONError(w, http.StatusUnsupportedMediaType, "compressed request bodies are not supported")
			return
		}

		next.ServeHTTP(w, r)
	})
}

type rateEntry struct {
	key     string
	count   int
	resetAt time.Time
}

type RateLimiter struct {
	limit          int
	window         time.Duration
	trustedProxies []netip.Prefix
	maxEntries     int
	now            func() time.Time

	mu      sync.Mutex
	entries map[string]*list.Element
	order   *list.List
}

func NewRateLimiter(limit int, window time.Duration, trustedProxies []netip.Prefix) *RateLimiter {
	return &RateLimiter{
		limit:          limit,
		window:         window,
		trustedProxies: trustedProxies,
		maxEntries:     defaultMaxRateLimitEntries,
		now:            time.Now,
		entries:        make(map[string]*list.Element),
		order:          list.New(),
	}
}

func (l *RateLimiter) Middleware(next http.Handler) http.Handler {
	return l.MiddlewareByKey(func(r *http.Request) string {
		return clientIP(r, l.trustedProxies)
	})(next)
}

func (l *RateLimiter) MiddlewareByKey(keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}

			if allowed, retryAfter := l.Allow(key); !allowed {
				WriteRateLimitError(w, retryAfter)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func WriteRateLimitError(w http.ResponseWriter, retryAfter time.Duration) {
	seconds := max(int(math.Ceil(retryAfter.Seconds())), 1)
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeJSONError(w, http.StatusTooManyRequests, "too many requests")
}

func (l *RateLimiter) Allow(key string) (bool, time.Duration) {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweepFrontLocked(now, maxSweepPerCall)

	if element, exists := l.entries[key]; exists {
		entry := element.Value.(*rateEntry)
		if now.Before(entry.resetAt) {
			if entry.count >= l.limit {
				return false, entry.resetAt.Sub(now)
			}

			entry.count++

			return true, 0
		}

		entry.count = 1
		entry.resetAt = now.Add(l.window)
		l.order.MoveToBack(element)

		return true, 0
	}

	l.evictForInsertLocked(now)

	entry := &rateEntry{key: key, count: 1, resetAt: now.Add(l.window)}
	l.entries[key] = l.order.PushBack(entry)

	return true, 0
}

func (l *RateLimiter) IsAllowed(key string) (bool, time.Duration) {
	now := l.now()

	l.mu.Lock()
	defer l.mu.Unlock()

	element, exists := l.entries[key]
	if !exists {
		return true, 0
	}

	entry := element.Value.(*rateEntry)
	if !now.Before(entry.resetAt) {
		l.order.Remove(element)
		delete(l.entries, key)

		return true, 0
	}

	if entry.count >= l.limit {
		return false, entry.resetAt.Sub(now)
	}

	return true, 0
}

func (l *RateLimiter) Record(key string) {
	_, _ = l.Allow(key)
}

func (l *RateLimiter) sweepFrontLocked(now time.Time, maxSteps int) {
	for range maxSteps {
		front := l.order.Front()
		if front == nil {
			return
		}

		entry := front.Value.(*rateEntry)
		if now.Before(entry.resetAt) {
			return
		}

		l.order.Remove(front)
		delete(l.entries, entry.key)
	}
}

func (l *RateLimiter) evictForInsertLocked(now time.Time) {
	for len(l.entries) >= l.maxEntries {
		front := l.order.Front()
		if front == nil {
			return
		}

		entry := front.Value.(*rateEntry)
		l.order.Remove(front)
		delete(l.entries, entry.key)

		if now.Before(entry.resetAt) {
			return
		}
	}
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
