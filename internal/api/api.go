// Package api serves the observer HTTP surface of the runtime: health,
// readiness, snapshots, durable event backfill, the WebSocket world stream
// and the admin budget view. It also has the door for a creature's mind. Every body and stream message it writes is an
// encoded contract (validated before it leaves). Failed WebSocket handshakes
// are answered by coder/websocket in plain text.
//
// Ownership: Wave 1D (observer protocol, WebSocket stream). Wave 0A provides
// the read-only endpoints and the security baseline.
package api

import (
	"compress/gzip"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/budget"
	"symbios/internal/runtime"
)

const (
	maxRequestBody   = 64 << 10
	defaultPageLimit = 100
	maxPageLimit     = 500
)

// Server wires runtime state to HTTP.
type Server struct {
	Runtime    *runtime.Runtime
	Events     runtime.EventLog
	Budget     *budget.Ledger // nil disables /v1/admin/budget
	AdminToken string         // empty disables every admin endpoint
	// CreatureKey opens the door for a creature's mind (door.go). Empty keeps
	// it shut.
	CreatureKey string
	Logger      *slog.Logger
	// StreamHeartbeat is the stream's heartbeat interval; zero means 2 s.
	// It must stay within hello's 100 ms to 60 s.
	StreamHeartbeat time.Duration

	doors doorway
}

// Handler returns the routed handler with the baseline middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /v1/worlds/{worldId}/snapshot", s.snapshot)
	mux.HandleFunc("GET /v1/worlds/{worldId}/blocks", s.blockWorld)
	mux.HandleFunc("GET /v1/worlds/{worldId}/events", s.events)
	mux.HandleFunc("GET /v1/worlds/{worldId}/stream", s.stream)
	mux.HandleFunc("GET /v1/worlds/{worldId}/creatures/{creatureId}/mind", s.creatureKey(s.mind))
	mux.HandleFunc("GET /v1/admin/budget", s.admin(s.budgetStatus))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "no such endpoint")
	})
	return s.baseline(mux)
}

func (s *Server) logger() *slog.Logger {
	if s.Logger == nil {
		return slog.Default()
	}
	return s.Logger
}

// baseline adds body limits, no-store caching, nosniff and panic recovery.
func (s *Server) baseline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.logger().Error("api: panic", "path", r.URL.Path, "panic", v)
				s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// admin requires "Authorization: Bearer <SYMBIOS_ADMIN_TOKEN>". Comparison is
// constant-time over SHA-256 digests so token length does not leak.
func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.AdminToken == "" {
			s.fail(w, http.StatusForbidden, contracts.ErrorCodeForbidden, "admin endpoints are disabled (SYMBIOS_ADMIN_TOKEN unset)")
			return
		}
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		want := sha256.Sum256([]byte(s.AdminToken))
		have := sha256.Sum256([]byte(got))
		if !ok || subtle.ConstantTimeCompare(want[:], have[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="symbios-admin"`)
			s.fail(w, http.StatusUnauthorized, contracts.ErrorCodeUnauthorized, "missing or invalid admin token")
			return
		}
		next(w, r)
	}
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) ready(w http.ResponseWriter, _ *http.Request) {
	if !s.Runtime.Running() {
		s.fail(w, http.StatusServiceUnavailable, contracts.ErrorCodeUnavailable, "simulation loop not running")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ready\n"))
}

func (s *Server) world(w http.ResponseWriter, r *http.Request) bool {
	if contracts.WorldID(r.PathValue("worldId")) != s.Runtime.WorldID() {
		s.fail(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "unknown world")
		return false
	}
	return true
}

func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	s.write(w, http.StatusOK, s.Runtime.Snapshot())
}

func chunkIndices(rawQuery string) ([]int, error) {
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil, errors.New("malformed query")
	}
	values, ok := q["chunks"]
	if !ok {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, errors.New("supply a single list")
	}
	const limit = 512
	parts := strings.SplitN(values[0], ",", limit+1)
	if len(parts) > limit {
		return nil, errors.New("at most 512 chunks per request")
	}
	indices := make([]int, 0, len(parts))
	for _, part := range parts {
		// ParseUint in base 10 accepts unsigned ASCII decimal digits only.
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil || n > 5119 {
			return nil, errors.New("expected decimal indices from 0 to 5119")
		}
		indices = append(indices, int(n))
	}
	return indices, nil
}

func (s *Server) blockWorld(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	indices, err := chunkIndices(r.URL.RawQuery)
	if err != nil {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "chunks: "+err.Error())
		return
	}
	data, err := s.Runtime.BlockWorld(indices)
	if err != nil {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "chunks: "+err.Error())
		return
	}
	body, err := contracts.Encode(data)
	if err != nil {
		s.logger().Error("api: block response violates contract", "err", err)
		s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "response failed contract validation")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	gz := gzip.NewWriter(w)
	_, writeErr := gz.Write(body)
	closeErr := gz.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		s.logger().Error("api: writing block download", "err", err)
	}
}

// events serves GET /v1/worlds/{id}/events?after=<cursor>&limit=<n>.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	q := r.URL.Query()
	after, err := intParam(q.Get("after"), 0, 0, 1<<53-1)
	if err != nil {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "after: "+err.Error())
		return
	}
	limit, err := intParam(q.Get("limit"), defaultPageLimit, 1, maxPageLimit)
	if err != nil {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "limit: "+err.Error())
		return
	}
	id := s.Runtime.WorldID()
	if cur := s.Events.Cursor(id); contracts.EventCursor(after) > cur {
		// The client holds a cursor from another log (e.g. a non-durable
		// store that restarted). It must discard state and resync.
		s.fail(w, http.StatusConflict, contracts.ErrorCodeConflict, fmt.Sprintf("cursor %d is ahead of the log (%d)", after, cur))
		return
	}
	evs, more, err := s.Events.After(r.Context(), id, contracts.EventCursor(after), int(limit))
	if err != nil {
		s.logger().Error("api: events", "err", err)
		s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "event log unavailable")
		return
	}
	cursor := contracts.EventCursor(after)
	if n := len(evs); n > 0 {
		cursor = contracts.EventCursor(evs[n-1].Seq)
	}
	s.write(w, http.StatusOK, contracts.EventPage{WorldID: id, Events: evs, Cursor: cursor, HasMore: more})
}

func (s *Server) budgetStatus(w http.ResponseWriter, r *http.Request) {
	if s.Budget == nil {
		s.fail(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "budget ledger not configured")
		return
	}
	st, err := s.Budget.Status(r.Context())
	if err != nil {
		s.logger().Error("api: budget status", "err", err)
		s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "budget ledger unavailable")
		return
	}
	s.write(w, http.StatusOK, st)
}

func intParam(raw string, def, lo, hi int64) (int64, error) {
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < lo || v > hi {
		return 0, fmt.Errorf("must be an integer in [%d, %d]", lo, hi)
	}
	return v, nil
}

// write encodes v through the contract validator. A projection that violates
// its own contract is a server bug and becomes a 500, never a bad body.
func (s *Server) write(w http.ResponseWriter, status int, v contracts.Contract) {
	body, err := contracts.Encode(v)
	if err != nil {
		s.logger().Error("api: response violates contract", "contract", v.SchemaName(), "err", err)
		s.fail(w, http.StatusInternalServerError, contracts.ErrorCodeInternal, "response failed contract validation")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (s *Server) fail(w http.ResponseWriter, status int, code contracts.ErrorCode, msg string) {
	body, err := contracts.Encode(contracts.APIError{Code: code, Message: msg})
	if err != nil {
		body = []byte(`{"code":"internal","message":"error encoding failed"}`)
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// NewHTTPServer applies conservative timeouts. They bound HTTP requests and
// stream handshakes only: hijacking a connection for the WebSocket stream
// clears its deadlines.
func NewHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}

// ErrUnsafeBind is returned when the runtime would listen beyond loopback
// without an admin token.
var ErrUnsafeBind = errors.New("api: refusing to bind a non-loopback address without SYMBIOS_ADMIN_TOKEN")

// CheckBind allows loopback addresses freely; anything else (including
// ":8080" and "0.0.0.0") requires an admin token to be configured.
func CheckBind(addr, adminToken string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("api: bad listen address %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	if adminToken == "" {
		return ErrUnsafeBind
	}
	return nil
}
