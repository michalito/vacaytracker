package middleware

import (
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"vacaytracker-api/internal/dto"
)

// RateLimiter allows a number of requests per client in a window of time. The client is
// whatever its user counts by: a user ID or an address.
type RateLimiter struct {
	limit  int
	length time.Duration

	mu          sync.Mutex
	windows     map[string]*rateLimitWindow
	nextCleanup time.Time
}

// rateLimitWindow counts the requests of one client. The next window is a new one, so a slot
// that is given back late cannot free one there.
type rateLimitWindow struct {
	count int
	ends  time.Time
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{limit: limit, length: window, windows: make(map[string]*rateLimitWindow)}
}

// removeExpired forgets the clients that have gone away, once per window
func (rl *RateLimiter) removeExpired(now time.Time) {
	if now.Before(rl.nextCleanup) {
		return
	}
	for client, window := range rl.windows {
		if now.After(window.ends) {
			delete(rl.windows, client)
		}
	}
	rl.nextCleanup = now.Add(rl.length)
}

// take counts a request of a client. It reports whether the request is allowed, and in which
// window it was counted.
func (rl *RateLimiter) take(client string) (window *rateLimitWindow, remaining int, allowed bool) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	rl.removeExpired(now)
	window = rl.windows[client]
	if window == nil || now.After(window.ends) {
		window = &rateLimitWindow{ends: now.Add(rl.length)}
		rl.windows[client] = window
	}

	if window.count >= rl.limit {
		return window, 0, false
	}
	window.count++
	return window, rl.limit - window.count, true
}

// giveBack makes a request count for nothing
func (rl *RateLimiter) giveBack(window *rateLimitWindow) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	window.count--
}

// takeOrAbort counts a request and sets the rate limit headers. If the client has used up its
// requests, it answers with an error and returns nil.
func (rl *RateLimiter) takeOrAbort(c *gin.Context, client string) *rateLimitWindow {
	window, remaining, allowed := rl.take(client)

	c.Header("X-RateLimit-Limit", strconv.Itoa(rl.limit))
	c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
	if !allowed {
		seconds := math.Ceil(time.Until(window.ends).Seconds())
		c.Header("Retry-After", strconv.Itoa(max(1, int(seconds))))
		AbortWithError(c, dto.ErrRateLimitExceededError())
		return nil
	}
	return window
}

// FailureMiddleware limits the failed requests per client address, for the login.
//
// A request is counted before it is handled, so that many at once cannot get past the limit,
// and no longer counts once it has succeeded. An office that shares one address can therefore
// sign in at the same time of day.
func (rl *RateLimiter) FailureMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		window := rl.takeOrAbort(c, network(c.ClientIP()))
		if window == nil {
			return
		}

		c.Next()

		if c.Writer.Status() == http.StatusOK {
			rl.giveBack(window)
		}
	}
}

// network returns what an address counts by. An IPv6 client can pick any address of its network,
// usually a /64, so that is what counts.
func network(address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil || ip.Is4() || ip.Is4In6() {
		return address
	}
	prefix, err := ip.WithZone("").Prefix(64)
	if err != nil {
		return address
	}
	return prefix.String()
}

// LoginRateLimiter creates the rate limiter for failed logins (5 per minute and address)
func LoginRateLimiter() *RateLimiter {
	return NewRateLimiter(5, time.Minute)
}

// APIRateLimiter creates the rate limiter for signed-in users (100 requests per minute and user)
func APIRateLimiter() *RateLimiter {
	return NewRateLimiter(100, time.Minute)
}
