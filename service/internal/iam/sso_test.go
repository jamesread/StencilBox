package iam

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	clientapiconnect "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1/clientapi_pbconnect"
	armlayer "github.com/jamesread/armature-iam/layer"
	"github.com/jamesread/armature-iam/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testJWTSecret = "test-hmac-secret"
	testJWTHeader = "Cf-Access-Jwt-Assertion"
	testJWTCookie = "CF_Authorization"
	testJWTIssuer = "https://team.cloudflareaccess.com"
	testJWTAud    = "test-aud"
)

func testJWTAuthYAML() map[string]any {
	return map[string]any{
		"jwt": map[string]any{
			"hmacSecret":    testJWTSecret,
			"issuer":        testJWTIssuer,
			"aud":           testJWTAud,
			"claimUsername": "email",
			"header":        testJWTHeader,
			"cookieName":    testJWTCookie,
		},
	}
}

func signTestJWT(t *testing.T, email string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"email": email,
		"iss":   testJWTIssuer,
		"aud":   testJWTAud,
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	s, err := tok.SignedString([]byte(testJWTSecret))
	require.NoError(t, err)
	return s
}

func TestJWTAutoCreatesUser(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	require.NoError(t, Bootstrap(ctx, st))

	layer, err := NewAuthLayer(st, testJWTAuthYAML())
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, clientapiconnect.StencilBoxApiServiceInitProcedure, nil)
	req.Header.Set(testJWTHeader, signTestJWT(t, "alice@example.com"))
	info, err := layer.Handle(ctx, req)
	require.NoError(t, err)

	au, ok := info.(*armlayer.AuthenticatedUser)
	require.True(t, ok, "JWT request should be authenticated")
	assert.Equal(t, "alice@example.com", au.User.Username)

	user, err := st.GetUserByUsername(ctx, "alice@example.com")
	require.NoError(t, err)
	require.NotNil(t, user)
	assert.Equal(t, store.UserCreatedBySSO, user.CreatedBy)
}

func TestNoAuthConfigIgnoresJWT(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	require.NoError(t, Bootstrap(ctx, st))

	layer, err := NewAuthLayer(st, nil)
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, clientapiconnect.StencilBoxApiServiceGetStatusProcedure, nil)
	req.Header.Set(testJWTHeader, signTestJWT(t, "bob@example.com"))
	info, err := layer.Handle(ctx, req)
	require.NoError(t, err, "GetStatus is allowed unauthenticated")
	assert.Nil(t, info)

	user, err := st.GetUserByUsername(ctx, "bob@example.com")
	require.NoError(t, err)
	assert.Nil(t, user)
}

func TestStripJWTIfOptedOut(t *testing.T) {
	j := jwtSourcesFromAuthYAML(testJWTAuthYAML())

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", nil)
	req.Header.Set(testJWTHeader, "token")
	req.AddCookie(&http.Cookie{Name: testJWTCookie, Value: "token"})
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "sid"})
	assert.Same(t, req, j.stripJWTIfOptedOut(req), "not opted out: unchanged")

	req.AddCookie(&http.Cookie{Name: SSOOptOutCookieName, Value: "1"})
	stripped := j.stripJWTIfOptedOut(req)
	assert.Empty(t, stripped.Header.Get(testJWTHeader))
	_, err := stripped.Cookie(testJWTCookie)
	require.ErrorIs(t, err, http.ErrNoCookie)
	sid, err := stripped.Cookie(CookieName)
	require.NoError(t, err, "the session cookie is kept")
	assert.Equal(t, "sid", sid.Value)
	assert.Equal(t, "token", req.Header.Get(testJWTHeader), "the original request is untouched")

	none := jwtSourcesFromAuthYAML(nil)
	assert.Same(t, req, none.stripJWTIfOptedOut(req), "no JWT configured: unchanged")
}

func TestOptedOutBrowserSeesNoJWTUser(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	require.NoError(t, Bootstrap(ctx, st))
	layer, err := NewAuthLayer(st, testJWTAuthYAML())
	require.NoError(t, err)

	var gotUser bool
	h := layer.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = armlayer.UserFromContext(r.Context()) != nil
	}))

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, clientapiconnect.StencilBoxApiServiceGetStatusProcedure, nil)
	req.Header.Set(testJWTHeader, signTestJWT(t, "carol@example.com"))
	h.ServeHTTP(httptest.NewRecorder(), req)
	assert.True(t, gotUser, "JWT signs in")

	req.AddCookie(&http.Cookie{Name: SSOOptOutCookieName, Value: "1"})
	h.ServeHTTP(httptest.NewRecorder(), req)
	assert.False(t, gotUser, "opted out: JWT ignored")
}

func TestSSOOptOutCookie(t *testing.T) {
	layer, err := NewAuthLayer(newStore(t), testJWTAuthYAML())
	require.NoError(t, err)

	_, ok := layer.SSOOptOutCookie(nil, http.Header{})
	assert.False(t, ok, "no JWT on the request: no opt-out cookie")

	header := http.Header{}
	header.Set(testJWTHeader, "token")
	header.Set("X-Forwarded-Proto", "https")
	c, ok := layer.SSOOptOutCookie(nil, header)
	require.True(t, ok)
	assert.Equal(t, SSOOptOutCookieName, c.Name)
	assert.True(t, c.Secure)
	assert.False(t, c.HttpOnly, "the web UI clears it to sign in with SSO again")
	assert.Positive(t, c.MaxAge)
}
