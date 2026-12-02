package keycloak

import (
	"context"
	"fmt"
	"time"

	"github.com/Nerzal/gocloak/v13"

	"gitlab.bbdev.team/vh/vh-srv-profile/common"
)

type KeycloakService interface {
	UpdateUser(ctx context.Context, keycloakID string, firstName *string, lastName *string) error
}

type KeycloakServiceFactory func() KeycloakService

func KeycloakAPIFactory() KeycloakService {
	return NewKeycloakAPI()
}

type KeycloakAPI struct {
	kc *gocloak.GoCloak
}

func NewKeycloakAPI() *KeycloakAPI {
	c := new(KeycloakAPI)
	c.kc = newGoCloak()
	return c
}

// requestTimeout bounds one request to Keycloak. gocloak's resty client has no
// timeout of its own, and ServiceClient logs in on context.Background(), so a
// Keycloak that accepts the connection and never answers would hold the caller
// forever. A var so tests can shorten it.
var requestTimeout = 30 * time.Second

func newGoCloak() *gocloak.GoCloak {
	kc := gocloak.NewClient(common.Config.KeycloakServerUrl)
	gocloak.SetLegacyWildFlySupport()(kc)
	kc.RestyClient().SetTimeout(requestTimeout)
	return kc
}

func (c *KeycloakAPI) UpdateUser(ctx context.Context, keycloakID string, firstName *string, lastName *string) error {
	tokenSource := ctx.Value(common.CtxTokenSource).(TokenSource)
	token, err := tokenSource.Token()
	if err != nil {
		return fmt.Errorf("tokenSource.Token(): %w", err)
	}
	user, infoErr := c.kc.GetUserByID(ctx, token, common.Config.KeycloakRealm, keycloakID)

	if infoErr != nil {
		return infoErr
	}

	if firstName != nil {
		firstName = user.FirstName
	}

	if lastName != nil {
		lastName = user.LastName
	}

	// only update the user if user details are not same
	if *user.ID == keycloakID &&
		user.FirstName == firstName &&
		user.LastName == lastName {
		return nil
	}

	// Only update firstName & lastName
	user.FirstName = firstName
	user.LastName = lastName

	if err = c.kc.UpdateUser(ctx, token, common.Config.KeycloakRealm, *user); err != nil {
		return fmt.Errorf("keycloak.UpdateUser(): %w", err)
	}

	return nil
}
