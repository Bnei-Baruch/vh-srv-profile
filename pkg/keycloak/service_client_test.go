package keycloak

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"

	"gitlab.bbdev.team/vh/vh-srv-profile/common"
)

func TestClaimsValid_UnexpiredTokenIsValid(t *testing.T) {
	claims := jwt.MapClaims{"exp": float64(time.Now().Add(time.Minute).Unix())}
	c := &ServiceClient{claims: &claims}

	assert.NoError(t, c.claimsValid())
}

func TestClaimsValid_ExpiredTokenIsInvalid(t *testing.T) {
	claims := jwt.MapClaims{"exp": float64(time.Now().Add(-time.Minute).Unix())}
	c := &ServiceClient{claims: &claims}

	assert.ErrorIs(t, c.claimsValid(), jwt.ErrTokenExpired)
}

// A Keycloak that accepts the connection and never answers must fail the
// login once requestTimeout passes. ServiceClient logs in on
// context.Background(), so the client timeout is the only bound.
func TestServiceClient_GivesUpOnAKeycloakThatNeverAnswers(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer server.Close()
	defer close(release)

	savedURL, savedTimeout := common.Config.KeycloakServerUrl, requestTimeout
	common.Config.KeycloakServerUrl, requestTimeout = server.URL, 100*time.Millisecond
	t.Cleanup(func() { common.Config.KeycloakServerUrl, requestTimeout = savedURL, savedTimeout })

	c := NewServiceClient()

	start := time.Now()
	_, err := c.Token()

	assert.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
}
