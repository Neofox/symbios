package api

import (
	"crypto/subtle"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// letters lists the letters the world keeps.
func (s *Server) letters(w http.ResponseWriter, r *http.Request) {
	if s.world(w, r) {
		s.write(w, http.StatusOK, contracts.LetterPage{WorldID: s.Runtime.WorldID(), Letters: s.Runtime.Letters()})
	}
}

// postLetter is the only thing a visitor can do to the world (ADR 0029). A
// page of another site cannot do it with the visitor's browser: it must come
// from this origin, as JSON. Where the runtime may listen beyond loopback the
// operator has set an admin token, and then it takes that token too.
func (s *Server) postLetter(w http.ResponseWriter, r *http.Request) {
	if !s.world(w, r) {
		return
	}
	if err := http.NewCrossOriginProtection().Check(r); err != nil {
		s.fail(w, http.StatusForbidden, contracts.ErrorCodeForbidden, "letters from another site are not taken")
		return
	}
	// A page can point a name of its own at this computer. Then its letters look
	// as if they came from here, and only the name gives it away. With a token the
	// token decides, because then the runtime may have a name.
	if s.AdminToken == "" && !s.known(r.Host) {
		s.fail(w, http.StatusForbidden, contracts.ErrorCodeForbidden, "letters are not taken at this address")
		return
	}
	if s.AdminToken != "" {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(s.AdminToken)) != 1 {
			s.fail(w, http.StatusForbidden, contracts.ErrorCodeForbidden, "this runtime takes letters only with the admin token")
			return
		}
	}
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "a letter is sent as application/json")
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "unreadable body")
		return
	}
	var letter contracts.NewLetter
	if err := contracts.DecodeInto(raw, &letter); err != nil {
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeInvalidContract, "not a letter: 1 to 600 characters of words, and a name of up to 40")
		return
	}
	switch posted, err := s.Runtime.PostLetter(r.Context(), letter); {
	case err == nil:
		s.write(w, http.StatusCreated, posted)
	case errors.Is(err, world.ErrNoLetter):
		s.fail(w, http.StatusBadRequest, contracts.ErrorCodeBadRequest, "there is nothing to read in the letter")
	case errors.Is(err, world.ErrNoLetterBox):
		s.fail(w, http.StatusNotFound, contracts.ErrorCodeNotFound, "this world has no letter box")
	case errors.Is(err, world.ErrLetterBoxFull):
		s.fail(w, http.StatusConflict, contracts.ErrorCodeConflict, "the letter box is full: the last letters are not read yet")
	default:
		s.logger().Error("api: letter", "err", err)
		s.fail(w, http.StatusServiceUnavailable, contracts.ErrorCodeUnavailable, "the simulation is not running")
	}
}

// known reports whether a request was made to this computer by its own name or
// address, or by a name that its owner has given to the viewer.
func (s *Server) known(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	if host == "localhost" || slices.ContainsFunc(s.Hosts, func(h string) bool { return strings.EqualFold(h, host) }) {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}
