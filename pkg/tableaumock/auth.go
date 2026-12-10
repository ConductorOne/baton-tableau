package tableaumock

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	authHeader         = "X-Tableau-Auth"
	maxJWTLifetime     = 10 * time.Minute
	patSessionLifetime = "240:00:00"

	AuthMethodPAT = "pat"
	AuthMethodJWT = "jwt"
)

type Session struct {
	Token     string
	UserID    string
	Method    string
	PATName   string
	Scopes    []string
	CreatedAt time.Time
}

func (s *Session) Unrestricted() bool {
	return s.Scopes == nil
}

func (s *Session) Allows(scope string) bool {
	switch scope {
	case ScopePublic, ScopeSession:
		return true
	case ScopeUnscoped:
		return s.Unrestricted()
	}
	if s.Unrestricted() {
		return true
	}
	for _, granted := range s.Scopes {
		if granted == scope {
			return true
		}
		if prefix, ok := strings.CutSuffix(granted, "*"); ok && strings.HasPrefix(scope, prefix) {
			return true
		}
	}
	return false
}

func newToken() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("tableaumock: generate token: %w", err))
	}
	return hex.EncodeToString(b)
}

func (s *Server) authorize(token, scope string) (*Session, error) {
	if token == "" {
		return nil, errNoCredentials()
	}
	s.mu.Lock()
	session, ok := s.sessions[token]
	s.mu.Unlock()
	if !ok {
		return nil, errInvalidCredentials()
	}
	if !session.Allows(scope) {
		return session, errInvalidCredentials()
	}
	return session, nil
}

func (s *Server) Sessions() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, *sess)
	}
	return out
}

func (s *Server) ExpireToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

func (s *Server) ExpireAllSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]*Session{}
}

func (s *Server) NewSession(username string, scopes []string) (string, error) {
	u, ok := s.Store.UserByName(username)
	if !ok {
		return "", fmt.Errorf("tableaumock: unknown user %q", username)
	}
	session := &Session{Token: newToken(), UserID: u.ID, Method: AuthMethodJWT, Scopes: scopes, CreatedAt: s.now()}
	s.mu.Lock()
	s.sessions[session.Token] = session
	s.mu.Unlock()
	return session.Token, nil
}

type signinRequest struct {
	Credentials *struct {
		PersonalAccessTokenName   *string `json:"personalAccessTokenName"`
		PersonalAccessTokenSecret *string `json:"personalAccessTokenSecret"`
		JWT                       *string `json:"jwt"`
		Site                      *struct {
			ContentURL string `json:"contentUrl"`
		} `json:"site"`
	} `json:"credentials"`
}

const (
	detailEmptySigninBody = "Required request body is missing: public com.tableausoftware.api.rest.IRestApiResponse " +
		"com.tableausoftware.api.rest.auth.RestApiAuthController.signIn(com.tableausoftware.api.rest.util.RestApiVersion," +
		"com.tableausoftware.api.rest.viewmodels.TsRequest,jakarta.servlet.http.HttpServletRequest," +
		"jakarta.servlet.http.HttpServletResponse) throws java.lang.Exception"
	detailMissingElements = payloadMalformed + ". (0x5CE10192 : The request is missing the credentials or site elements)"
	detailTwoCredentials  = "The request contains two or more different types of credentials. Please provide only one type of credential. " +
		"Valid credential type can be either personalAccessToken with clientId, jsonWebToken or username and password. " +
		"(0x5CE10192 : The request contains two or more different types of credentials)"
	detailEmptyCredential = "The credential is empty in the request. Please provide a valid credential in request. " +
		"Accepted credential type are personalAccessToken with clientId, jsonWebToken or username and password. " +
		"(0x5CE10192 : The credential is empty in the request)"
	detailInvalidPAT   = "The personal access token you provided is invalid."
	detailSigninPrefix = "Error signing in to Tableau Server"
)

func signinCode(code int) string {
	return fmt.Sprintf("%s (%d)", detailSigninPrefix, code)
}

func handleSignin(c *Context) (int, any, error) {
	if len(bytes.TrimSpace(c.Body)) == 0 {
		return 0, nil, errBadRequest(detailEmptySigninBody)
	}
	var req signinRequest
	if err := json.Unmarshal(c.Body, &req); err != nil {
		return 0, nil, errBadRequest(payloadMalformed)
	}
	creds := req.Credentials
	if creds == nil || creds.Site == nil {
		return 0, nil, errBadRequest(detailMissingElements)
	}
	if creds.JWT != nil && creds.PersonalAccessTokenName != nil {
		return 0, nil, errBadRequest(detailTwoCredentials)
	}
	site := c.Store.Site()
	var session *Session
	var err error
	switch {
	case creds.JWT != nil && *creds.JWT != "":
		session, err = c.Server.signinJWT(*creds.JWT)
	case creds.PersonalAccessTokenName != nil && *creds.PersonalAccessTokenName != "":
		secret := ""
		if creds.PersonalAccessTokenSecret != nil {
			secret = *creds.PersonalAccessTokenSecret
		}
		session, err = c.Server.signinPAT(*creds.PersonalAccessTokenName, secret)
	default:
		return 0, nil, errBadRequest(detailEmptyCredential)
	}
	if err != nil {
		return 0, nil, err
	}
	if !strings.EqualFold(creds.Site.ContentURL, site.ContentURL) {
		return 0, nil, errSignin(detailSigninPrefix)
	}
	c.Server.mu.Lock()
	if session.Method == AuthMethodPAT {
		for token, existing := range c.Server.sessions {
			if existing.Method == AuthMethodPAT && existing.PATName == session.PATName {
				delete(c.Server.sessions, token)
			}
		}
	}
	c.Server.sessions[session.Token] = session
	c.Server.mu.Unlock()

	type credentials struct {
		Site                      map[string]string `json:"site"`
		User                      wireID            `json:"user"`
		EstimatedTimeToExpiration string            `json:"estimatedTimeToExpiration,omitempty"`
		Token                     string            `json:"token"`
	}
	out := credentials{
		Site:  map[string]string{"contentUrl": site.ContentURL, "id": site.ID},
		User:  wireID{ID: session.UserID},
		Token: session.Token,
	}
	if session.Method == AuthMethodPAT {
		out.EstimatedTimeToExpiration = patSessionLifetime
	}
	return http.StatusOK, map[string]any{"credentials": out}, nil
}

func (s *Server) signinPAT(name, secret string) (*Session, error) {
	s.mu.Lock()
	pat, ok := s.pats[name]
	s.mu.Unlock()
	if secret == "" {
		return nil, errSignin(signinCode(16))
	}
	if !ok || !hmac.Equal([]byte(pat.Secret), []byte(secret)) {
		return nil, errSignin(detailInvalidPAT)
	}
	u, ok := s.Store.UserByName(pat.Username)
	if !ok {
		return nil, errSignin(signinCode(16))
	}
	return &Session{Token: newToken(), UserID: u.ID, Method: AuthMethodPAT, PATName: name, CreatedAt: s.now()}, nil
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Iss string `json:"iss"`
}

type jwtClaims struct {
	Iss string          `json:"iss"`
	Sub string          `json:"sub"`
	Aud json.RawMessage `json:"aud"`
	Exp *float64        `json:"exp"`
	Jti string          `json:"jti"`
	Scp json.RawMessage `json:"scp"`
}

func decodeSegment(seg string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(seg, "="))
	if err != nil {
		return fmt.Errorf("decode jwt segment: %w", err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("parse jwt segment: %w", err)
	}
	return nil
}

func (s *Server) signinJWT(token string) (*Session, error) {
	invalid := errSignin(signinCode(10084))
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, invalid
	}
	var header jwtHeader
	var claims jwtClaims
	if decodeSegment(parts[0], &header) != nil || decodeSegment(parts[1], &claims) != nil {
		return nil, invalid
	}
	s.mu.Lock()
	app, ok := s.apps[header.Kid]
	s.mu.Unlock()
	if !ok {
		return nil, errSignin(signinCode(10085))
	}
	if claims.Iss != app.ClientID || (header.Iss != "" && header.Iss != app.ClientID) {
		return nil, errSignin(signinCode(10089))
	}
	mac := hmac.New(sha256.New, []byte(app.SecretValue))
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[2], "="))
	if header.Alg != "HS256" || err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, invalid
	}
	if !audienceIsTableau(claims.Aud) {
		return nil, invalid
	}
	now := s.now()
	if claims.Exp == nil {
		return nil, invalid
	}
	exp := time.Unix(int64(*claims.Exp), 0)
	if !exp.After(now) {
		return nil, invalid
	}
	if exp.After(now.Add(maxJWTLifetime)) {
		return nil, errSignin(signinCode(10096))
	}
	u, ok := s.Store.UserByName(claims.Sub)
	if !ok {
		return nil, errSignin(signinCode(16))
	}
	scopes, err := parseScopes(claims.Scp)
	if err != nil {
		return nil, invalid
	}
	return &Session{Token: newToken(), UserID: u.ID, Method: AuthMethodJWT, Scopes: scopes, CreatedAt: now}, nil
}

func audienceIsTableau(raw json.RawMessage) bool {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single == "tableau"
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, a := range many {
			if a == "tableau" {
				return true
			}
		}
	}
	return false
}

func parseScopes(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return []string{single}, nil
	}
	scopes := []string{}
	if err := json.Unmarshal(raw, &scopes); err != nil {
		return nil, fmt.Errorf("parse scp claim: %w", err)
	}
	return scopes, nil
}

func handleSignout(c *Context) (int, any, error) {
	c.Server.ExpireToken(c.Session.Token)
	return http.StatusNoContent, nil, nil
}

func authRoutes() []Route {
	return []Route{
		{Method: http.MethodPost, Pattern: "/auth/signin", Scope: ScopePublic, Handler: handleSignin},
		{Method: http.MethodPost, Pattern: "/auth/signout", Scope: ScopeSession, Handler: handleSignout},
	}
}

func SignJWT(app ConnectedApp, claims map[string]any) string {
	header := map[string]any{"alg": "HS256", "typ": "JWT", "kid": app.SecretID, "iss": app.ClientID}
	h, _ := json.Marshal(header)
	cl, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(cl)
	mac := hmac.New(sha256.New, []byte(app.SecretValue))
	_, _ = mac.Write([]byte(input))
	return input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
