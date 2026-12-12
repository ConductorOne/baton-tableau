package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/conductorone/baton-sdk/pkg/uhttp"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	sessionLossBody = `{"error":{"summary":"Unauthorized Access","detail":"Invalid authentication credentials were provided.","code":"401002"}}`
	siteBody        = `{"site":{"id":"site-1","name":"Site"}}`
)

type reloginServer struct {
	*httptest.Server
	signins  atomic.Int32
	requests atomic.Int32
	validTok atomic.Value
}

func newReloginServer(t *testing.T) *reloginServer {
	t.Helper()

	rs := &reloginServer{}
	rs.validTok.Store("fresh-token")
	rs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/auth/signin") {
			rs.signins.Add(1)
			_, _ = w.Write([]byte(`{"credentials":{"token":"fresh-token","site":{"id":"site-1"},"user":{"id":"me"}}}`))
			return
		}
		rs.requests.Add(1)
		if r.Header.Get("X-Tableau-Auth") != rs.validTok.Load().(string) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(sessionLossBody))
			return
		}
		_, _ = w.Write([]byte(siteBody))
	}))
	t.Cleanup(rs.Close)
	return rs
}

func (rs *reloginServer) client(t *testing.T, token string) *Client {
	t.Helper()

	c := newTestClient(t, rs.Server)
	c.session = newSession(token)
	c.login = func(ctx context.Context) (*Credentials, error) {
		return Login(ctx, rs.Client(), rs.URL, Config{
			SiteID:              testSiteId,
			PersonalAccessToken: &PersonalAccessToken{Name: "n", Secret: "s"},
		})
	}
	return c
}

func TestDoRequest_ReloginOnSessionLoss(t *testing.T) {
	t.Parallel()

	rs := newReloginServer(t)
	c := rs.client(t, "stale-token")

	site, _, err := c.GetSite(context.Background())
	require.NoError(t, err)
	require.Equal(t, "site-1", site.ID)
	require.EqualValues(t, 1, rs.signins.Load())
	require.EqualValues(t, 2, rs.requests.Load())

	_, _, err = c.GetSite(context.Background())
	require.NoError(t, err)
	require.EqualValues(t, 1, rs.signins.Load())
}

func TestDoRequest_PersistentUnauthorizedSignsInOnce(t *testing.T) {
	t.Parallel()

	rs := newReloginServer(t)
	rs.validTok.Store("never-issued")
	c := rs.client(t, "stale-token")

	_, _, err := c.GetSite(context.Background())
	require.Error(t, err)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.EqualValues(t, 1, rs.signins.Load())
	require.EqualValues(t, 2, rs.requests.Load())
}

func TestDoRequest_ParallelUnauthorizedSignsInOnce(t *testing.T) {
	t.Parallel()

	const workers = 16

	rs := newReloginServer(t)
	c := rs.client(t, "stale-token")

	start := make(chan struct{})
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := c.GetSite(context.Background())
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.EqualValues(t, 1, rs.signins.Load())
}

type opaqueBody struct {
	r io.Reader
}

func (o *opaqueBody) Read(p []byte) (int, error)  { return o.r.Read(p) }
func (o *opaqueBody) Write(p []byte) (int, error) { return len(p), nil }

func TestDoRequest_NonRewindableBodyIsNotRetried(t *testing.T) {
	t.Parallel()

	rs := newReloginServer(t)
	c := rs.client(t, "stale-token")

	u, err := url.Parse(rs.URL + "/sites/" + testSiteId)
	require.NoError(t, err)

	withBody := func() (io.ReadWriter, map[string]string, error) {
		return &opaqueBody{r: strings.NewReader(`{}`)}, nil, nil
	}

	_, err = c.doRequest(context.Background(), http.MethodPut, u, nil, nil, uhttp.RequestOption(withBody))
	require.Error(t, err)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.EqualValues(t, 0, rs.signins.Load())
	require.EqualValues(t, 1, rs.requests.Load())
}

func TestDoRequest_RewindableBodyIsRetried(t *testing.T) {
	t.Parallel()

	var bodies []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/auth/signin") {
			_, _ = w.Write([]byte(`{"credentials":{"token":"fresh-token","site":{"id":"site-1"}}}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(raw))
		mu.Unlock()
		if r.Header.Get("X-Tableau-Auth") != "fresh-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(sessionLossBody))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(t, srv)
	c.login = func(ctx context.Context) (*Credentials, error) {
		return Login(ctx, srv.Client(), srv.URL, Config{
			SiteID:              testSiteId,
			PersonalAccessToken: &PersonalAccessToken{Name: "n", Secret: "s"},
		})
	}

	u, err := url.Parse(srv.URL + "/sites/" + testSiteId + "/users")
	require.NoError(t, err)

	_, err = c.doRequest(context.Background(), http.MethodPost, u, nil, map[string]string{"k": "v"})
	require.NoError(t, err)
	require.Len(t, bodies, 2)
	require.Equal(t, bodies[0], bodies[1])
	require.Contains(t, bodies[1], `"k":"v"`)
}

func TestDoRequest_SigninFailureIsNotRetried(t *testing.T) {
	t.Parallel()

	var signins, requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		if strings.HasSuffix(r.URL.Path, "/auth/signin") {
			signins.Add(1)
			_, _ = w.Write([]byte(`{"error":{"code":"401001","summary":"Signin Error","detail":"The personal access token you provided is invalid."}}`))
			return
		}
		requests.Add(1)
		_, _ = w.Write([]byte(sessionLossBody))
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(t, srv)
	c.login = func(ctx context.Context) (*Credentials, error) {
		return Login(ctx, srv.Client(), srv.URL, Config{
			SiteID:              testSiteId,
			PersonalAccessToken: &PersonalAccessToken{Name: "n", Secret: "s"},
		})
	}

	_, _, err := c.GetSite(context.Background())
	require.Error(t, err)
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.ErrorContains(t, err, "personal access token you provided is invalid")
	require.EqualValues(t, 1, signins.Load())
	require.EqualValues(t, 1, requests.Load())
}

func TestDoRequest_OtherUnauthorizedCodesAreNotRetried(t *testing.T) {
	t.Parallel()

	var signins, requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/auth/signin") {
			signins.Add(1)
		} else {
			requests.Add(1)
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"401000","summary":"Denied","detail":"nope"}}`))
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(t, srv)
	c.login = func(ctx context.Context) (*Credentials, error) {
		signins.Add(1)
		return &Credentials{Token: "x"}, nil
	}

	_, _, err := c.GetSite(context.Background())
	require.Error(t, err)
	require.EqualValues(t, 0, signins.Load())
	require.EqualValues(t, 1, requests.Load())
}

func newSigninStatusClient(t *testing.T, signinStatus int, signins *atomic.Int32) *Client {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/auth/signin") {
			signins.Add(1)
			w.WriteHeader(signinStatus)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(sessionLossBody))
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(t, srv)
	c.login = func(ctx context.Context) (*Credentials, error) {
		return Login(ctx, srv.Client(), srv.URL, Config{
			SiteID:              testSiteId,
			PersonalAccessToken: &PersonalAccessToken{Name: "n", Secret: "s"},
		})
	}
	return c
}

func TestDoRequest_SigninUnavailableKeepsRetryableCode(t *testing.T) {
	t.Parallel()

	var signins atomic.Int32
	c := newSigninStatusClient(t, http.StatusServiceUnavailable, &signins)

	_, _, err := c.GetSite(context.Background())
	require.Error(t, err)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.EqualValues(t, 1, signins.Load())
}

func TestDoRequest_SigninTooManyRequestsKeepsRetryableCode(t *testing.T) {
	t.Parallel()

	var signins atomic.Int32
	c := newSigninStatusClient(t, http.StatusTooManyRequests, &signins)

	_, _, err := c.GetSite(context.Background())
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.EqualValues(t, 1, signins.Load())
}

func TestDoRequest_SigninUnauthorizedIsUnauthenticated(t *testing.T) {
	t.Parallel()

	var signins atomic.Int32
	c := newSigninStatusClient(t, http.StatusUnauthorized, &signins)

	_, _, err := c.GetSite(context.Background())
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.EqualValues(t, 1, signins.Load())
}

func TestDoRequest_CancelledSigninIsNotRewrapped(t *testing.T) {
	t.Parallel()

	rs := newReloginServer(t)
	c := rs.client(t, "stale-token")
	c.login = func(ctx context.Context) (*Credentials, error) {
		return nil, context.Canceled
	}

	_, _, err := c.GetSite(context.Background())
	require.ErrorIs(t, err, context.Canceled)
	require.NotEqual(t, codes.Unauthenticated, status.Code(err))
}

func TestLogin_MapsHTTPStatusToCode(t *testing.T) {
	t.Parallel()

	cases := map[int]codes.Code{
		http.StatusUnauthorized:        codes.Unauthenticated,
		http.StatusTooManyRequests:     codes.Unavailable,
		http.StatusInternalServerError: codes.Unavailable,
		http.StatusBadGateway:          codes.Unavailable,
	}
	for httpStatus, want := range cases {
		var signins atomic.Int32
		c := newSigninStatusClient(t, httpStatus, &signins)
		_, err := c.login(context.Background())
		require.Equal(t, want, status.Code(err), "HTTP %d", httpStatus)
	}
}

func TestDoRequest_SigninTransportFailureIsUnavailable(t *testing.T) {
	t.Parallel()

	var signins atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/auth/signin") {
			signins.Add(1)
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(sessionLossBody))
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(t, srv)
	c.login = func(ctx context.Context) (*Credentials, error) {
		return Login(ctx, srv.Client(), srv.URL, Config{
			SiteID:              testSiteId,
			PersonalAccessToken: &PersonalAccessToken{Name: "n", Secret: "s"},
		})
	}

	_, _, err := c.GetSite(context.Background())
	require.Error(t, err)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.EqualValues(t, 1, signins.Load())
}

func TestLogin_ContextErrorsKeepNoCode(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Login(ctx, srv.Client(), srv.URL, Config{
		SiteID:              testSiteId,
		PersonalAccessToken: &PersonalAccessToken{Name: "n", Secret: "s"},
	})
	require.ErrorIs(t, err, context.Canceled)
	require.NotEqual(t, codes.Unavailable, status.Code(err))
}
