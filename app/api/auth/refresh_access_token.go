package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/oauth2"

	"github.com/France-ioi/AlgoreaBackend/v2/app/auth"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

func (srv *Service) refreshAccessToken(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
	//nolint:forcetypeassert // panic if the type is wrong
	cookieParameters := httpRequest.Context().Value(ctxKeyParsedCookieParameters).(*CookieParameters)
	cookieAttributes := srv.resolveSessionCookieAttributesFromCookieParameters(httpRequest, cookieParameters)

	user := srv.GetUser(httpRequest)
	store := srv.GetStore(httpRequest)
	sessionID := srv.GetSessionID(httpRequest)
	oldAccessToken := auth.BearerTokenFromContext(httpRequest.Context())

	var newToken string
	var expiresIn int32
	var refreshed bool

	service.MustNotBeError(store.WithNamedLock(
		fmt.Sprintf("session_%d", sessionID), -1*time.Second, // we use the context timeout
		func(store *database.DataStore) error {
			sessionMostRecentToken, err := store.AccessTokens().GetMostRecentValidTokenForSession(sessionID)
			service.MustNotBeError(err)

			if sessionMostRecentToken.Token != oldAccessToken || sessionMostRecentToken.TooNewToRefresh {
				// We return the most recent token if the input token is not the most recent one or if it is too new to refresh.
				// Note: we know that the token is valid because we checked it in the middleware.
				newToken = sessionMostRecentToken.Token
				expiresIn = sessionMostRecentToken.SecondsUntilExpiry
			} else {
				if user.IsTempUser {
					newToken, expiresIn, err = auth.RefreshTempUserSession(store, user.GroupID, sessionID)
				} else {
					// We should not allow concurrency in this part because the login module generates not only
					// a new access token, but also a new refresh token and revokes the old one. We want to prevent
					// usage of the old refresh token for that reason.
					newToken, expiresIn, err = srv.refreshTokens(httpRequest.Context(), store, user, sessionID)
				}
				service.MustNotBeError(err)
				refreshed = true
			}
			return nil
		}))

	if refreshed {
		service.MustNotBeError(store.AccessTokens().DeleteExpiredTokensOfUser(user.GroupID))
	}

	srv.respondWithNewAccessToken(
		responseWriter, httpRequest, service.CreationSuccess[map[string]any], newToken, expiresIn, cookieAttributes, nil)
	return nil
}

func (srv *Service) refreshTokens(
	ctx context.Context,
	store *database.DataStore,
	user *database.User,
	sessionID int64,
) (newToken string, expiresIn int32, err error) {
	var refreshToken string
	err = store.Sessions().Where("session_id = ?", sessionID).
		PluckFirst("refresh_token", &refreshToken).Error()
	if refreshToken == "" {
		logging.EntryFromContext(ctx).Warnf("No refresh token found in the DB for user %d", user.GroupID)
		return "", 0, service.ErrNotFound(errors.New("no refresh token found in the DB for the authenticated user"))
	}
	service.MustNotBeError(err)
	// oldToken is invalid since its AccessToken is empty, so the lib will refresh it
	oldToken := &oauth2.Token{RefreshToken: refreshToken}
	oauthConfig := auth.GetOAuthConfig(srv.AuthConfig)
	token, err := oauthConfig.TokenSource(ctx, oldToken).Token()

	deleteSessionFunc := func() {
		service.MustNotBeError(store.Sessions().Delete("session_id = ? AND refresh_token = ?", sessionID, refreshToken).Error())
	}

	var retrieveError *oauth2.RetrieveError
	if errors.As(err, &retrieveError) && isDeadRefreshError(retrieveError) {
		logging.EntryFromContext(ctx).Warnf(
			"The refresh token is invalid for user %d (OAuth error: %q, description: %q)",
			user.GroupID, retrieveError.ErrorCode, retrieveError.ErrorDescription)

		deleteSessionFunc()
		return "", 0, service.ErrNotFound(errors.New("the refresh token is invalid"))
	}

	service.MustNotBeError(err)

	expiresIn, err = validateAndGetExpiresInFromOAuth2Token(token)
	if err != nil {
		deleteSessionFunc()
		return "", 0, err
	}

	service.MustNotBeError(store.InTransaction(func(store *database.DataStore) error {
		// insert the new access token
		service.MustNotBeError(store.AccessTokens().InsertNewToken(sessionID, token.AccessToken, expiresIn))
		if refreshToken != token.RefreshToken {
			service.MustNotBeError(store.Sessions().
				Where("session_id = ?", sessionID).
				UpdateColumn("refresh_token", token.RefreshToken).
				Error(),
			)
		}

		newToken = token.AccessToken

		return nil
	}))
	return newToken, expiresIn, nil
}

// isDeadRefreshError tells whether the login module refused the refresh because the grant is no longer valid.
// The error code is matched rather than the description since the description varies
// ("Session not active", "unknown refresh_token") while meaning the same thing.
func isDeadRefreshError(retrieveError *oauth2.RetrieveError) bool {
	return retrieveError.ErrorCode == "invalid_grant" ||
		(retrieveError.Response != nil && retrieveError.Response.StatusCode == http.StatusUnauthorized)
}
