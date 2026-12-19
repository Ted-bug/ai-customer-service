package api

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aics/ai-customer-service/internal/pkg/httpx"
)

type rateBucket struct {
	count int
	reset time.Time
}

// rateLimiter 是按 key 计数的内存限流器，用于保护登录与注册接口。
type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rateBucket
	now     func() time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: make(map[string]*rateBucket), now: time.Now}
}

// Exceeded 返回 key 是否已达上限以及距离窗口重置的时间。
func (l *rateLimiter) Exceeded(key string, limit int) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	bucket, ok := l.buckets[key]
	now := l.now()
	if !ok || now.After(bucket.reset) {
		return false, 0
	}
	if bucket.count >= limit {
		return true, bucket.reset.Sub(now)
	}
	return false, 0
}

// Add 记录一次失败或调用；超过窗口自动重新计数。
func (l *rateLimiter) Add(key string, window time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	// 定期清理过期条目，避免长时间运行后内存持续增长。
	if len(l.buckets) > 10000 {
		for k, b := range l.buckets {
			if now.After(b.reset) {
				delete(l.buckets, k)
			}
		}
	}
	bucket, ok := l.buckets[key]
	if !ok || now.After(bucket.reset) {
		l.buckets[key] = &rateBucket{count: 1, reset: now.Add(window)}
		return
	}
	bucket.count++
}

// Reset 清除指定 key 的计数，例如登录成功后。
func (l *rateLimiter) Reset(key string) {
	l.mu.Lock()
	delete(l.buckets, key)
	l.mu.Unlock()
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func writeTooManyRequests(w http.ResponseWriter, retry time.Duration, message string) {
	seconds := int(retry.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	httpx.WriteError(w, http.StatusTooManyRequests, message)
}
