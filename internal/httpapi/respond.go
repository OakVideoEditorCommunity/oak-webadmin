package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"oak-webadmin/internal/meta"
	"oak-webadmin/internal/postgres"
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "请求体必须是有效的 JSON，且字段不受支持")
		return false
	}
	if decoder.More() {
		writeError(w, http.StatusBadRequest, "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func serviceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, meta.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, meta.ErrConflict), errors.Is(err, meta.ErrLastAdmin):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, postgres.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL 暂不可用，请稍后重试")
	default:
		log.Printf("控制面操作失败: %v", err)
		writeError(w, http.StatusInternalServerError, "操作失败，请检查服务日志")
	}
}

type rateLimiter struct {
	sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]rateEntry
}

type rateEntry struct {
	count int
	start time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, entries: map[string]rateEntry{}}
}

func (l *rateLimiter) allow(key string) bool {
	now := time.Now()
	entry := l.entries[key]
	return now.Sub(entry.start) > l.window || entry.count < l.limit
}

func (l *rateLimiter) hit(key string) {
	now := time.Now()
	entry := l.entries[key]
	if now.Sub(entry.start) > l.window {
		entry = rateEntry{start: now}
	}
	entry.count++
	l.entries[key] = entry
}

func remoteAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
