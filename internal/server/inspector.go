package server

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// RequestLog records a compact snapshot of recent HTTP traffic for offline debugging.
type RequestLog struct {
	Time     string `json:"time"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Status   int    `json:"status"`
	Duration string `json:"duration"`
	CStatHdr string `json:"xMockCStat,omitempty"`
	Profile  string `json:"xMockProfile,omitempty"`
}

const maxRequestLogs = 50

type requestRing struct {
	mu      sync.RWMutex
	entries []RequestLog
}

func (rr *requestRing) Add(e RequestLog) {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	rr.entries = append(rr.entries, e)
	if len(rr.entries) > maxRequestLogs {
		rr.entries = append([]RequestLog(nil), rr.entries[len(rr.entries)-maxRequestLogs:]...)
	}
}

func (rr *requestRing) List(limit int) []RequestLog {
	rr.mu.RLock()
	defer rr.mu.RUnlock()
	n := len(rr.entries)
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]RequestLog, 0, limit)
	for i := n - 1; i >= n-limit; i-- {
		out = append(out, rr.entries[i])
	}
	return out
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (s *Server) handleRequests(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":       true,
		"requests": s.logs.List(maxRequestLogs),
	})
}

func newRequestLog(r *http.Request, status int, started time.Time) RequestLog {
	return RequestLog{
		Time:     started.Format("15:04:05"),
		Method:   r.Method,
		Path:     r.URL.Path,
		Status:   status,
		Duration: time.Since(started).Round(time.Microsecond).String(),
		CStatHdr: r.Header.Get("X-Mock-CStat"),
		Profile:  r.Header.Get("X-Mock-Profile"),
	}
}
