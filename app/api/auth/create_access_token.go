package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"github.com/go-chi/render"
	"github.com/jinzhu/gorm"
	"golang.org/x/oauth2"

	"github.com/France-ioi/AlgoreaBackend/v2/app/auth"
	"github.com/France-ioi/AlgoreaBackend/v2/app/database"
	"github.com/France-ioi/AlgoreaBackend/v2/app/domain"
	"github.com/France-ioi/AlgoreaBackend/v2/app/event"
	"github.com/France-ioi/AlgoreaBackend/v2/app/logging"
	"github.com/France-ioi/AlgoreaBackend/v2/app/loginmodule"
	"github.com/France-ioi/AlgoreaBackend/v2/app/rand"
	"github.com/France-ioi/AlgoreaBackend/v2/app/service"
)

type ctxKey int

const (
	ctxKeyParsedCookieParameters ctxKey = iota
)

const maxNumberOfUserSessionsToKeep = 10

// swagger:operation POST /auth/token auth accessTokenCreate
//
//	---
//	summary: Create or refresh an access token, may create a temporary user
//	description:
//
//		This service is called by the frontend in the following contexts
//			- After the user successfully logs-in on the login-module
//			- When the frontend loads, to verify if the user is already logged-in,
//				because if token are only stored in cookies, the frontend never has the hand on it and so does not know
//				on launch whether the user is logged or not.
//				If the user is not already logged, a temporary user is created.
//
//
//		To avoid the spamming of the sessions table with session creation, we store a maximum of 10 sessions per user.
//		When we reach this limit, we delete the oldest session of the user.
//
//
//		The `{code}` parameter is an output of the login-module after a successful login.
//
//		* If the `{code}` is given and the "Authorization" header is not given.
//			This happens after the client successfully logged on the login-module.
//			Then,
//			the service converts the given OAuth2 authorization code into tokens,
//			creates or updates the authenticated user in the DB with the data returned by the login module,
//			and saves new access & refresh tokens into the DB as well.
//			If OAuth2 authentication has used the PKCE extension, the `{code_verifier}` should be provided
//			so it can be sent together with the `{code}` to the authentication server.
//
//
//		* If the `{code}` is not given while the "Authorization" header or/and the "access_token" cookie is given
//			(when both are given, the "Authorization" header is used, and the cookie gets deleted),
//			and if the authentication is valid.
//			This happens when the frontend app loads and the user is already logged-in.
//			Then,
//
//
//			1. If the access token used isn't the most recent access token of the user, we return the most recent access token.
//
//
//			2. If the access token used is the most recent access token of the user, and it has been refreshed AFTER 5 minutes ago,
//				we just return it.
//
//
//			3. If the access token used is the most recent access token of the user, and it has been refreshed BEFORE 5 minutes ago,
//				we refresh the access token and return the new access token
//				(locally for temporary users or via the login module for normal users) and
//				saves it into the DB keeping only the input token and the new token.
//				Since the login module responds with both access and refresh tokens, the service updates the user's
//				refresh token in this case as well.
//				We also delete all the expired tokens of the user to keep the database leaner.
//				If there is no refresh token for the user in the DB or if the login module refuses the refresh token
//				(an `invalid_grant` OAuth error or an HTTP 401 status), the session is deleted (when a refresh token exists)
//				and the 'not found' error is returned.
//
//
//		* If the `{code}` is not given,
//			and if the authentication is not given (no "Authorization" header and no "access_token" cookie) or is invalid.
//			This happens when the frontend app loads, and the user is not logged-in, or if the authentication
//			is not valid anymore.
//			Then,
//			if `create_temp_user_if_not_authorized`=`true`,
//			we create a temporary user and log-in the user as it.
//			This happens from the frontend when a user that was once logged-in comes back to the website after the token expired.
//			Otherwise,
//			if `create_temp_user_if_not_authorized`=`false`,
//			an error is returned.
//			This happens from the frontend when a user that is logged-in becomes inactive for a while, while the tab is	still open.
//			When the tab is then restored, for example, after the computer comes back from sleep,
//			it tries to reconnect but the token has expired.
//			Note, when the tab is open and active, the frontend automatically refreshes the token before it expires.
//
//
//		If attributes of the old and the new 'access_token' cookies are different (or the token is returned in the JSON),
//		the old cookie gets deleted (otherwise, just overwritten).
//
//		If a cookie is given together with a `{code}`, the cookie is deleted.
//
//		`{default_language}` is used only if a temporary user is created.
//		If it is not provided, the `DEFAULT` definition of `default_language` in the `users` table is used.
//
//
//		The "Authorization" header is not allowed when the `{code}` is given.
//
//		The cookie's `SameSite` attribute is always `Strict` and is no longer caller-controlled
//		(the previously supported `cookie_same_site` parameter has been removed and is silently ignored).
//		If `{cookie_secure}` is not set explicitly to `0`, the cookie is also issued with the `Secure` attribute.
//	security: []
//	consumes:
//		- application/json
//		- application/x-www-form-urlencoded
//	parameters:
//		- name: code
//			in: query
//			description: OAuth2 code (can also be given in form data)
//			type: string
//		- name: code_verifier
//			in: query
//			description: OAuth2 PKCE code verifier  (can also be given in form data)
//			type: string
//		- name: redirect_uri
//			in: query
//			description: OAuth2 redirection URI
//			type: string
//		- name: use_cookie
//			in: query
//			description: If 1, set a cookie instead of returning the OAuth2 code in the data
//			type: integer
//			enum: [0,1]
//			default: 0
//		- name: cookie_secure
//			in: query
//			description: >
//				Whether to set the cookie with the `Secure` attribute.
//				Defaults to 1; set to 0 only when TLS is unavailable (e.g. local development over http://localhost).
//			type: integer
//			enum: [0,1]
//			default: 1
//		- name: create_temp_user_if_not_authorized
//			description: Whether to create a temporary user if the token is not provided or expired.
//			in: query
//			type: integer
//			enum: [0,1]
//			default: 0
//		- name: default_language
//			description: The temporary user's default language.	Only if `create_temp_user_if_not_authorized`=`true`.
//			in: query
//			type: string
//			maxLength: 3
//		- in: body
//			name: parameters
//			description: The optional parameters can be given in the body as well
//			schema:
//				type: object
//				properties:
//					code:
//						type: string
//						description: OAuth2 code
//					code_verifier:
//						type: string
//						description: OAuth2 PKCE code verifier
//					redirect_uri:
//						type: string
//						description: OAuth2 redirection URI
//					use_cookie:
//						type: boolean
//						description: If true, set a cookie instead of returning the OAuth2 code in the data
//					cookie_secure:
//						type: boolean
//						description: >
//							Whether to set the cookie with the `Secure` attribute.
//							Defaults to true; set to false only when TLS is unavailable
//							(e.g. local development over http://localhost).
//	responses:
//		"201":
//			description: >
//				Created.
//				Success response with the new access token"
//			in: body
//			schema:
//				"$ref": "#/definitions/userCreateTmpResponse"
//		"400":
//			"$ref": "#/responses/badRequestResponse"
//		"404":
//			"$ref": "#/responses/notFoundResponse"
//		"408":
//			"$ref": "#/responses/requestTimeoutResponse"
//		"500":
//			"$ref": "#/responses/internalErrorResponse"
func (srv *Service) createAccessToken(responseWriter http.ResponseWriter, httpRequest *http.Request) error {
	requestParameters, err := parseRequestParametersForCreateAccessToken(httpRequest)
	service.MustNotBeError(err)

	cookieAttributes := srv.resolveSessionCookieAttributesFromCookieParameters(httpRequest, requestParameters.CookieParameters)

	if requestParameters.Code != nil && len(httpRequest.Header["Authorization"]) != 0 {
		return service.ErrInvalidRequest(
			errors.New("only one of the 'code' parameter and the 'Authorization' header can be given"))
	}

	if requestParameters.Code == nil {
		var (
			requestContext context.Context
			authorized     bool
			reason         string
		)
		// The code is not given, requesting a new token from the given token.
		requestContext, authorized, reason, err = auth.ValidatesUserAuthentication(srv.Base, responseWriter, httpRequest)
		service.MustNotBeError(err)

		if authorized {
			service.AppHandler(srv.refreshAccessToken).
				ServeHTTP(responseWriter, httpRequest.WithContext(
					contextWithParsedCookieParameters(requestContext, requestParameters.CookieParameters)))
			return nil
		}

		var createTempUser bool
		createTempUser, err = service.ResolveURLQueryGetBoolFieldWithDefault(httpRequest, "create_temp_user_if_not_authorized", false)
		if err != nil {
			return service.ErrInvalidRequest(err)
		}

		if !createTempUser {
			return &service.APIError{
				HTTPStatusCode: http.StatusUnauthorized,
				EmbeddedError:  errors.New(reason),
			}
		}

		// createTempUser checks that the Authorization header is not present.
		// But from here, we want to be able to create a temporary user if the authorization is invalid,
		// for example, because it expired.
		// Since we don't need its value anymore, we just delete it.
		httpRequest.Header.Del("Authorization")

		service.AppHandler(srv.createTempUser).ServeHTTP(responseWriter, httpRequest)

		return nil
	}

	accessToken, expiresIn, _ := srv.createSessionFromAuthorizationCode(
		httpRequest, *requestParameters.Code, requestParameters.CodeVerifier, requestParameters.RedirectURI, nil)
	srv.respondWithNewAccessToken(
		responseWriter, httpRequest, service.CreationSuccess[map[string]any], accessToken, expiresIn, cookieAttributes, nil)
	return nil
}

// createSessionFromAuthorizationCode exchanges an authorization code the way coordinator sign-in does
// and stores the resulting session. It returns the access token, its lifetime, and the account login.
// defaultLanguage (nil for none) is used only when a new user is created and the login module gives no language.
func (srv *Service) createSessionFromAuthorizationCode(
	httpRequest *http.Request, code string, codeVerifier, redirectURI *string, defaultLanguage any,
) (accessToken string, expiresIn int32, login string) {
	oauthConfig := auth.GetOAuthConfig(srv.AuthConfig)
	var oauthOptions []oauth2.AuthCodeOption
	if codeVerifier != nil {
		oauthOptions = append(oauthOptions, oauth2.SetAuthURLParam("code_verifier", *codeVerifier))
	}
	if redirectURI != nil {
		oauthOptions = append(oauthOptions, oauth2.SetAuthURLParam("redirect_uri", *redirectURI))
	}

	token, err := oauthConfig.Exchange(httpRequest.Context(), code, oauthOptions...)
	service.MustNotBeError(err)

	expiresIn, err = validateAndGetExpiresInFromOAuth2Token(token)
	service.MustNotBeError(err)

	userProfile, err := loginmodule.NewClient(srv.AuthConfig.GetString("loginModuleURL")).
		GetUserProfile(httpRequest.Context(), token.AccessToken)
	service.MustNotBeError(err)

	domainConfig := domain.ConfigFromContext(httpRequest.Context())
	userIP := strings.SplitN(httpRequest.RemoteAddr, ":", 2)[0] //nolint:mnd // cut off the port

	var userID int64
	service.MustNotBeError(srv.GetStore(httpRequest).InTransaction(func(store *database.DataStore) error {
		userID = createOrUpdateUser(store.Users(), userProfile, domainConfig, userIP, defaultLanguage)
		logging.LogEntrySetField(httpRequest, "user_id", userID)
		service.MustNotBeError(store.Groups().StoreBadges(userProfile.Badges, userID, true))

		var sessionID int64
		service.MustNotBeError(store.RetryOnDuplicateKeyError("sessions", "PRIMARY", "session_id",
			func(retryStore *database.DataStore) error {
				sessionID = rand.Int63()
				return retryStore.Exec(
					"INSERT INTO sessions (session_id, user_id, refresh_token) VALUES (?, ?, ?)",
					sessionID, userID, token.RefreshToken).Error()
			}))
		service.MustNotBeError(store.AccessTokens().InsertNewToken(sessionID, token.AccessToken, expiresIn))

		// Delete the oldest sessions of the user keeping up to maxNumberOfUserSessionsToKeep sessions.
		store.Sessions().DeleteOldSessionsToKeepMaximum(userID, maxNumberOfUserSessionsToKeep)

		return nil
	}))

	event.Dispatch(httpRequest.Context(), event.TypeUserAuthenticated,
		userAuthenticatedEventPayload(userID, userProfile, userIP))

	return token.AccessToken, expiresIn, userProfile.Login
}

func (srv *Service) respondWithNewAccessToken(responseWriter http.ResponseWriter, httpRequest *http.Request,
	rendererGenerator func(map[string]any) render.Renderer, token string, expiresIn int32,
	cookieAttributes *auth.SessionCookieAttributes, extra map[string]any,
) {
	response := map[string]any{
		"expires_in": expiresIn,
	}
	maps.Copy(response, extra)
	oldCookieAttributes := auth.SessionCookieAttributesFromContext(httpRequest.Context())
	if oldCookieAttributes == nil {
		oldCookieAttributes = &auth.SessionCookieAttributes{}
		_, *oldCookieAttributes = auth.ParseSessionCookie(httpRequest)
	}
	if oldCookieAttributes.UseCookie && *oldCookieAttributes != *cookieAttributes {
		http.SetCookie(responseWriter, oldCookieAttributes.SessionCookie("", -1000))
	}
	if cookieAttributes.UseCookie {
		http.SetCookie(responseWriter, cookieAttributes.SessionCookie(token, expiresIn))
	} else {
		response["access_token"] = token
	}
	service.MustNotBeError(render.Render(responseWriter, httpRequest, rendererGenerator(response)))
}

func (srv *Service) resolveSessionCookieAttributesFromCookieParameters(httpRequest *http.Request, cookieParameters *CookieParameters) (
	cookieAttributes *auth.SessionCookieAttributes,
) {
	cookieAttributes = &auth.SessionCookieAttributes{}
	if cookieParameters.UseCookie != nil && *cookieParameters.UseCookie {
		cookieAttributes.UseCookie = true
		cookieAttributes.Domain = domain.CurrentDomainFromContext(httpRequest.Context())
		cookieAttributes.Path = srv.ServerConfig.GetString("rootPath")
		// SameSite is always Strict for newly emitted cookies: the frontend never needs the
		// session cookie to be sent on cross-site requests, and Strict both mitigates CSRF
		// and aligns with the ongoing third-party cookie phase-out across browsers.
		cookieAttributes.SameSite = true
		// Secure defaults to true so that the access token is never sent over plain HTTP.
		// Callers must explicitly opt out with cookie_secure=0 (e.g. local development over
		// http://localhost where TLS is not available).
		cookieAttributes.Secure = cookieParameters.CookieSecure == nil || *cookieParameters.CookieSecure
	}
	return cookieAttributes
}

func setParametersFromMap(requestParameters any, requestData map[string]string) error {
	reflRequestParameters := reflect.ValueOf(requestParameters).Elem()
	reflRequestParametersType := reflRequestParameters.Type()
	for i := range reflRequestParameters.NumField() {
		field := reflRequestParameters.Field(i)
		fieldType := reflRequestParametersType.Field(i)
		if fieldType.Type.Elem().Kind() == reflect.Struct {
			field.Set(reflect.New(fieldType.Type.Elem()))
			if err := setParametersFromMap(field.Interface(), requestData); err != nil {
				return err
			}
			continue
		}

		jsonTagParts := strings.Split(fieldType.Tag.Get("json"), ",")
		fieldName := jsonTagParts[0]
		value, ok := requestData[fieldName]
		if !ok {
			continue
		}

		if fieldType.Type.Elem().Kind() == reflect.Bool {
			boolValue, ok := map[string]bool{"0": false, "1": true}[value]
			if !ok {
				return fmt.Errorf("wrong value for %s (should have a boolean value (0 or 1))", fieldName)
			}
			field.Set(reflect.ValueOf(&boolValue))
		} else {
			field.Set(reflect.ValueOf(&value))
		}
	}
	return nil
}

func parseRequestParametersForCreateAccessToken(httpRequest *http.Request) (*createAccessTokenRequestParameters, error) {
	allowedParameters := []string{
		"code", "code_verifier", "redirect_uri",
		"use_cookie", "cookie_secure",
	}
	var requestParameters createAccessTokenRequestParameters
	requestData := make(map[string]string, len(allowedParameters))
	query := httpRequest.URL.Query()
	for _, parameterName := range allowedParameters {
		extractOptionalParameter(query, parameterName, requestData)
	}
	err := setParametersFromMap(&requestParameters, requestData)
	if err != nil {
		return nil, service.ErrInvalidRequest(err)
	}

	contentType := strings.ToLower(strings.TrimSpace(
		strings.SplitN(httpRequest.Header.Get("Content-Type"), ";", 2)[0])) //nolint:mnd // cut off the parameters, keep only the media type
	switch contentType {
	case "application/json":
		if err := parseJSONParams(httpRequest, &requestParameters); err != nil {
			return nil, err
		}
	case "application/x-www-form-urlencoded":
		err := httpRequest.ParseForm()
		if err != nil {
			return nil, service.ErrInvalidRequest(err)
		}
		requestData := make(map[string]string, len(allowedParameters))
		for _, parameterName := range allowedParameters {
			extractOptionalParameter(httpRequest.PostForm, parameterName, requestData)
		}
		if err = setParametersFromMap(&requestParameters, requestData); err != nil {
			return nil, service.ErrInvalidRequest(err)
		}
	}
	return &requestParameters, nil
}

// CookieParameters holds optional boolean parameters related to cookies.
type CookieParameters struct {
	UseCookie    *bool `json:"use_cookie"`
	CookieSecure *bool `json:"cookie_secure"`
}

type createAccessTokenRequestParameters struct {
	*CookieParameters

	Code         *string `json:"code"`
	CodeVerifier *string `json:"code_verifier"`
	RedirectURI  *string `json:"redirect_uri"`
}

func parseJSONParams(httpRequest *http.Request, requestParameters *createAccessTokenRequestParameters) error {
	defer func() { _, _ = io.Copy(io.Discard, httpRequest.Body) }()
	err := json.NewDecoder(httpRequest.Body).Decode(requestParameters)
	if err != nil {
		return service.ErrInvalidRequest(err)
	}
	return nil
}

func extractOptionalParameter(query url.Values, paramName string, requestData map[string]string) {
	if len(query[paramName]) != 0 {
		requestData[paramName] = query.Get(paramName)
	}
}

func createOrUpdateUser(
	userStore *database.UserStore, userProfile *loginmodule.UserProfile, domainConfig *domain.CtxConfig, userIP string,
	defaultLanguage any,
) int64 {
	var groupID int64
	err := userStore.WithExclusiveWriteLock().
		Where("login_id = ?", userProfile.LoginID).PluckFirst("group_id", &groupID).Error()

	userData := userProfile.ToMap()

	userData["latest_login_at"] = database.Now()
	userData["latest_activity_at"] = database.Now()
	userData["latest_profile_sync_at"] = database.Now()
	userData["last_ip"] = userIP

	if profileLanguage, ok := userData["default_language"]; ok && profileLanguage == nil {
		if defaultLanguage == nil {
			defaultLanguage = database.Default()
		}
		userData["default_language"] = defaultLanguage
	}

	badges := userData["badges"]
	delete(userData, "badges")
	defer func() { userData["badges"] = badges }()

	if gorm.IsRecordNotFoundError(err) {
		selfGroupID := createGroupFromLogin(userStore.Groups(), userProfile.Login, domainConfig)
		userData["temp_user"] = 0
		userData["registered_at"] = database.Now()
		userData["group_id"] = selfGroupID

		service.MustNotBeError(userStore.InsertMap(userData))
		service.MustNotBeError(userStore.Attempts().InsertMap(map[string]any{
			"participant_id": selfGroupID,
			"id":             0,
			"creator_id":     selfGroupID,
			"created_at":     database.Now(),
		}))

		return selfGroupID
	}
	service.MustNotBeError(err)

	found, err := userStore.GroupGroups().WithExclusiveWriteLock().Where("parent_group_id = ?", domainConfig.NonTempUsersGroupID).
		Where("child_group_id = ?", groupID).HasRows()
	service.MustNotBeError(err)
	groupsGroupsToCreate := make([]map[string]any, 0, 1)
	if !found {
		groupsGroupsToCreate = append(groupsGroupsToCreate,
			map[string]any{"parent_group_id": domainConfig.NonTempUsersGroupID, "child_group_id": groupID})
	}

	service.MustNotBeError(userStore.GroupGroups().CreateRelationsWithoutChecking(groupsGroupsToCreate))
	delete(userData, "default_language")
	service.MustNotBeError(userStore.ByID(groupID).UpdateColumn(userData).Error())
	return groupID
}

func createGroupFromLogin(store *database.GroupStore, login string, domainConfig *domain.CtxConfig) (selfGroupID int64) {
	service.MustNotBeError(store.RetryOnDuplicatePrimaryKeyError("groups", func(retryIDStore *database.DataStore) error {
		selfGroupID = retryIDStore.NewID()
		return retryIDStore.Groups().InsertMap(map[string]any{
			"id":          selfGroupID,
			"name":        login,
			"type":        "User",
			"description": login,
			"created_at":  database.Now(),
			"is_open":     false,
			"send_emails": false,
		})
	}))

	service.MustNotBeError(store.GroupGroups().CreateRelationsWithoutChecking([]map[string]any{
		{"parent_group_id": domainConfig.NonTempUsersGroupID, "child_group_id": selfGroupID},
	}))

	return selfGroupID
}

func contextWithParsedCookieParameters(ctx context.Context, cookieParameters *CookieParameters) context.Context {
	return context.WithValue(ctx, ctxKeyParsedCookieParameters, cookieParameters)
}

func userAuthenticatedEventPayload(userID int64, userProfile *loginmodule.UserProfile, userIP string) map[string]any {
	var profile any
	if userProfile.Profile != nil {
		profile = *userProfile.Profile
	}

	return map[string]any{
		"user_id":  strconv.FormatInt(userID, 10),
		"login_id": strconv.FormatInt(userProfile.LoginID, 10),
		"login":    userProfile.Login,
		"user_ip":  userIP,
		"profile":  profile,
	}
}
