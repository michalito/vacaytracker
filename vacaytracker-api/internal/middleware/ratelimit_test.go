package middleware

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"vacaytracker-api/internal/dto"
)

func TestRateLimiter_Take(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)

	_, remaining, allowed := rl.take("anna")
	assert.True(t, allowed)
	assert.Equal(t, 1, remaining)

	_, remaining, allowed = rl.take("anna")
	assert.True(t, allowed)
	assert.Equal(t, 0, remaining)

	_, remaining, allowed = rl.take("anna")
	assert.False(t, allowed)
	assert.Equal(t, 0, remaining)

	_, _, allowed = rl.take("ben")
	assert.True(t, allowed, "clients are independent")
}

func TestRateLimiter_NextWindow(t *testing.T) {
	// The limiter runs outside the bubble's life, so only its window is created here
	rl := &RateLimiter{windows: map[string]*rateLimitWindow{}, limit: 1, length: time.Minute}

	synctest.Test(t, func(t *testing.T) {
		old, _, allowed := rl.take("anna")
		require.True(t, allowed)
		_, _, allowed = rl.take("anna")
		require.False(t, allowed)

		time.Sleep(time.Minute + time.Second)

		_, _, allowed = rl.take("anna")
		assert.True(t, allowed, "a new window starts at zero")

		rl.giveBack(old)
		_, _, allowed = rl.take("anna")
		assert.False(t, allowed, "a slot of the last window frees none in this one")

		time.Sleep(time.Minute + time.Second)
		rl.removeExpired()
		assert.Empty(t, rl.windows)
	})
}

// loginRouter answers a login with the status its query asks for
func loginRouter(t *testing.T, rl *RateLimiter, trustedProxies ...string) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	require.NoError(t, router.SetTrustedProxies(trustedProxies))
	router.POST("/login", rl.FailureMiddleware(), func(c *gin.Context) {
		status, err := strconv.Atoi(c.Query("status"))
		require.NoError(t, err)
		c.Status(status)
	})
	return router
}

func login(router *gin.Engine, address string, status int, forwardedFor ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/login?status=%d", status), nil)
	req.RemoteAddr = net.JoinHostPort(address, "12345")
	if len(forwardedFor) > 0 {
		req.Header["X-Forwarded-For"] = forwardedFor
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestFailureMiddleware(t *testing.T) {
	const office = "203.0.113.7"

	t.Run("refuses an address after too many failures", func(t *testing.T) {
		router := loginRouter(t, NewRateLimiter(2, time.Minute))
		login(router, office, http.StatusUnauthorized)
		login(router, office, http.StatusUnauthorized)

		rec := login(router, office, http.StatusOK)

		assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		assert.Equal(t, dto.ErrRateLimitExceeded, errorCode(t, rec))
		seconds, err := strconv.Atoi(rec.Header().Get("Retry-After"))
		require.NoError(t, err)
		assert.InDelta(t, 60, seconds, 1)
		assert.Equal(t, "2", rec.Header().Get("X-RateLimit-Limit"))
		assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))

		assert.Equal(t, http.StatusOK, login(router, "203.0.113.8", http.StatusOK).Code, "other addresses are not affected")
	})

	t.Run("counts IPv6 clients by network", func(t *testing.T) {
		router := loginRouter(t, NewRateLimiter(2, time.Minute))
		login(router, "2001:db8:1:1::1", http.StatusUnauthorized)
		login(router, "2001:db8:1:1:ffff::2", http.StatusUnauthorized)

		assert.Equal(t, http.StatusTooManyRequests, login(router, "2001:db8:1:1::3", http.StatusOK).Code)
		assert.Equal(t, http.StatusOK, login(router, "2001:db8:1:2::1", http.StatusOK).Code)
	})

	// Some proxies write IPv4 addresses this way, and all of them are in the same IPv6 network
	t.Run("counts IPv4 clients in IPv6 notation by address", func(t *testing.T) {
		const proxy = "172.18.0.1"
		router := loginRouter(t, NewRateLimiter(2, time.Minute), proxy)
		login(router, proxy, http.StatusUnauthorized, "::ffff:203.0.113.7")
		login(router, proxy, http.StatusUnauthorized, "::ffff:203.0.113.7")

		assert.Equal(t, http.StatusTooManyRequests, login(router, proxy, http.StatusOK, "::ffff:203.0.113.7").Code)
		assert.Equal(t, http.StatusOK, login(router, proxy, http.StatusOK, "::ffff:203.0.113.8").Code)
	})

	t.Run("a whole office can sign in", func(t *testing.T) {
		router := loginRouter(t, NewRateLimiter(2, time.Minute))
		for range 20 {
			assert.Equal(t, http.StatusOK, login(router, office, http.StatusOK).Code)
		}
	})

	t.Run("a success does not forgive the failures", func(t *testing.T) {
		router := loginRouter(t, NewRateLimiter(2, time.Minute))
		login(router, office, http.StatusUnauthorized)
		login(router, office, http.StatusOK)
		login(router, office, http.StatusUnauthorized)

		assert.Equal(t, http.StatusTooManyRequests, login(router, office, http.StatusOK).Code)
	})

	t.Run("counts attempts that are still running", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		answer := make(chan struct{})
		var started, finished sync.WaitGroup
		started.Add(2)
		router := gin.New()
		router.POST("/login", NewRateLimiter(2, time.Minute).FailureMiddleware(), func(c *gin.Context) {
			started.Done()
			<-answer
			c.Status(http.StatusUnauthorized)
		})
		for range 2 {
			finished.Go(func() { login(router, office, http.StatusUnauthorized) })
		}
		started.Wait()

		assert.Equal(t, http.StatusTooManyRequests, login(router, office, http.StatusUnauthorized).Code)

		close(answer)
		finished.Wait()
	})
}

// The limit is worth nothing if a client can choose the address it is counted under
func TestFailureMiddleware_ClientAddress(t *testing.T) {
	const (
		proxy  = "172.18.0.1"
		client = "203.0.113.7"
	)
	madeUp := func(attempt int) string { return fmt.Sprintf("198.51.100.%d", attempt) }

	tests := []struct {
		name           string
		trustedProxies []string
		connection     string
		forwardedFor   func(attempt int) string
		wantLimited    bool
	}{
		{"made-up addresses, no proxy", nil, client, madeUp, true},
		{"made-up addresses, sent past the proxy", []string{proxy}, client, madeUp, true},
		{"made-up addresses, the proxy appended the real one", []string{proxy}, proxy,
			func(attempt int) string { return madeUp(attempt) + ", " + client }, true},
		{"one user behind the proxy", []string{"172.16.0.0/12"}, proxy,
			func(int) string { return client }, true},
		{"different users behind the proxy", []string{"172.16.0.0/12"}, proxy, madeUp, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := loginRouter(t, NewRateLimiter(2, time.Minute), tt.trustedProxies...)

			var last int
			for attempt := 1; attempt <= 3; attempt++ {
				last = login(router, tt.connection, http.StatusUnauthorized, tt.forwardedFor(attempt)).Code
			}

			if tt.wantLimited {
				assert.Equal(t, http.StatusTooManyRequests, last)
			} else {
				assert.Equal(t, http.StatusUnauthorized, last)
			}
		})
	}
}
