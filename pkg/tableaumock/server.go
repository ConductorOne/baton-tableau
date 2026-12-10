package tableaumock

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	DefaultAPIVersion     = "3.27"
	DefaultSiteContentURL = "examplesite"
	DefaultUsername       = "admin@example.com"
	DefaultPATName        = "mock-pat"
	DefaultPATSecret      = "mock-pat-secret"
	DefaultClientID       = "mock-client-id"
	DefaultSecretID       = "mock-secret-id"
	DefaultSecretValue    = "mock-secret-value"
)

type Server struct {
	URL   string
	Store *Store

	t      testing.TB
	http   *httptest.Server
	now    func() time.Time
	routes []Route

	mu       sync.Mutex
	pats     map[string]PAT
	apps     map[string]ConnectedApp
	sessions map[string]*Session
	faults   []*faultState
	requests []Request
}

type PAT struct {
	Name     string
	Secret   string
	Username string
}

type ConnectedApp struct {
	ClientID    string
	SecretID    string
	SecretValue string
}

type Option func(*config)

type config struct {
	seed  bool
	pats  []PAT
	apps  []ConnectedApp
	now   func() time.Time
	store *Store
}

func WithPAT(name, secret, username string) Option {
	return func(c *config) { c.pats = append(c.pats, PAT{Name: name, Secret: secret, Username: username}) }
}

func WithConnectedApp(clientID, secretID, secretValue string) Option {
	return func(c *config) {
		c.apps = append(c.apps, ConnectedApp{ClientID: clientID, SecretID: secretID, SecretValue: secretValue})
	}
}

func WithEmptyStore() Option {
	return func(c *config) { c.seed = false }
}

func WithStore(store *Store) Option {
	return func(c *config) { c.store = store }
}

func WithClock(now func() time.Time) Option {
	return func(c *config) { c.now = now }
}

func New(t testing.TB, opts ...Option) *Server {
	t.Helper()
	cfg := &config{
		seed: true,
		pats: []PAT{{Name: DefaultPATName, Secret: DefaultPATSecret, Username: DefaultUsername}},
		apps: []ConnectedApp{{ClientID: DefaultClientID, SecretID: DefaultSecretID, SecretValue: DefaultSecretValue}},
		now:  time.Now,
	}
	for _, opt := range opts {
		opt(cfg)
	}
	store := cfg.store
	if store == nil {
		store = NewStore()
		store.now = cfg.now
		if cfg.seed {
			store.SeedDefault()
		}
	}
	s := &Server{
		Store:    store,
		t:        t,
		now:      cfg.now,
		pats:     map[string]PAT{},
		apps:     map[string]ConnectedApp{},
		sessions: map[string]*Session{},
	}
	for _, p := range cfg.pats {
		s.pats[p.Name] = p
	}
	for _, a := range cfg.apps {
		s.apps[a.SecretID] = a
	}
	s.routes = defaultRoutes()
	s.http = httptest.NewServer(s)
	s.URL = s.http.URL
	t.Cleanup(s.Close)
	return s
}

func (s *Server) Close() {
	s.http.Close()
}

func (s *Server) BaseURL() string {
	return s.URL + "/api/" + DefaultAPIVersion
}

func (s *Server) Handle(routes ...Route) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes = append(append([]Route(nil), routes...), s.routes...)
}

type Request struct {
	Method  string
	Path    string
	Query   url.Values
	Body    []byte
	Token   string
	Scopes  []string
	Status  int
	Session *Session
}

func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) RequestsTo(method, pattern string) []Request {
	var out []Request
	for _, r := range s.Requests() {
		if method != "" && r.Method != method {
			continue
		}
		if _, ok := matchPattern(pattern, apiRelativePath(r.Path)); ok {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) ResetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
}

type Context struct {
	W       http.ResponseWriter
	R       *http.Request
	Body    []byte
	Version string
	Session *Session
	Store   *Store
	Server  *Server
	params  map[string]string
}

func (c *Context) Param(name string) string {
	return c.params[name]
}

func (c *Context) DecodeJSON(v any) error {
	if len(bytes.TrimSpace(c.Body)) == 0 {
		return errBadRequest(payloadMalformed)
	}
	if err := json.Unmarshal(c.Body, v); err != nil {
		return errBadRequest(payloadMalformed)
	}
	return nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, errBadRequest(payloadMalformed))
		return
	}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	entry := Request{
		Method: r.Method,
		Path:   r.URL.Path,
		Query:  r.URL.Query(),
		Body:   body,
		Token:  r.Header.Get(authHeader),
	}
	session := s.serve(rec, r, body)
	entry.Status = rec.status
	if session != nil {
		entry.Session = session
		entry.Scopes = session.Scopes
	}
	s.mu.Lock()
	s.requests = append(s.requests, entry)
	s.mu.Unlock()
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, body []byte) *Session {
	version, rel, ok := splitAPIPath(r.URL.Path)
	if !ok {
		writeError(w, errUnknownRoute())
		return nil
	}
	if !validVersion(version) {
		writeError(w, errUnknownVersion(version))
		return nil
	}
	if s.applyFault(w, r.Method, rel) {
		return nil
	}
	route, params, apiErr := s.match(r.Method, rel)
	if apiErr != nil {
		writeError(w, apiErr)
		return nil
	}
	ctx := &Context{W: w, R: r, Body: body, Version: version, Store: s.Store, Server: s, params: params}
	if route.Scope != ScopePublic {
		session, err := s.authorize(r.Header.Get(authHeader), route.Scope)
		if err != nil {
			writeError(w, err)
			return session
		}
		ctx.Session = session
	}
	if site, ok := params["site"]; ok && site != s.Store.Site().ID {
		writeError(w, errSiteNotFound(site))
		return ctx.Session
	}
	status, resp, err := route.Handler(ctx)
	if err != nil {
		writeError(w, err)
		return ctx.Session
	}
	writeJSON(w, status, resp)
	return ctx.Session
}

func splitAPIPath(p string) (string, string, bool) {
	rest, ok := strings.CutPrefix(p, "/api/")
	if !ok {
		return "", "", false
	}
	version, rel, _ := strings.Cut(rest, "/")
	return version, "/" + strings.TrimSuffix(rel, "/"), true
}

func apiRelativePath(p string) string {
	_, rel, ok := splitAPIPath(p)
	if !ok {
		return p
	}
	return rel
}

const (
	minMajor = 2
	maxMajor = 3
	maxMinor = 31
)

func validVersion(v string) bool {
	majorRaw, minorRaw, ok := strings.Cut(v, ".")
	if !ok {
		return false
	}
	major, err := strconv.Atoi(majorRaw)
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(minorRaw)
	if err != nil || minor < 0 {
		return false
	}
	if major < minMajor || major > maxMajor {
		return false
	}
	return major < maxMajor || minor <= maxMinor
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	if status == 0 {
		status = http.StatusOK
	}
	if body == nil || status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	data, err := json.Marshal(body)
	if err != nil {
		writeError(w, fmt.Errorf("tableaumock: marshal response: %w", err))
		return
	}
	w.Header().Set("Content-Type", "application/json;charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		apiErr = newAPIError(http.StatusInternalServerError, "500000", "Internal Server Error", err.Error())
	}
	writeAPIError(w, apiErr, nil)
}

func writeAPIError(w http.ResponseWriter, apiErr *APIError, header http.Header) {
	for k, vs := range header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	data, _ := json.Marshal(wireError{Error: wireErrorBody{Summary: apiErr.Summary, Detail: apiErr.Detail, Code: apiErr.Code}})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_, _ = w.Write(data)
}
