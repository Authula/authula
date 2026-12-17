package handlers

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	internaltests "github.com/Authula/authula/internal/tests"
	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/constants"
	plugintests "github.com/Authula/authula/plugins/email-password/tests"
	"github.com/Authula/authula/plugins/email-password/types"
)

type signInHandlerFixture struct {
	handler   *SignInHandler
	signIn    *plugintests.MockSignInUseCase
	sendEmail *plugintests.MockSendEmailVerificationUseCase
}

func newSignInHandlerFixture(t *testing.T) *signInHandlerFixture {
	t.Helper()

	fixture := &signInHandlerFixture{
		signIn:    new(plugintests.MockSignInUseCase),
		sendEmail: new(plugintests.MockSendEmailVerificationUseCase),
	}
	fixture.handler = &SignInHandler{
		Logger:                       &internaltests.MockLogger{},
		Config:                       &models.Config{Session: models.SessionConfig{ExpiresIn: time.Hour}},
		SignInUseCase:                fixture.signIn,
		SendEmailVerificationUseCase: fixture.sendEmail,
	}

	t.Cleanup(func() {
		fixture.signIn.AssertExpectations(t)
		fixture.sendEmail.AssertExpectations(t)
	})

	return fixture
}

func (f *signInHandlerFixture) expectSignIn(result *types.SignInResult, err error) {
	f.signIn.On("SignIn", mock.Anything, "user@example.com", "password123", (*string)(nil), mock.Anything, mock.Anything).Return(result, err).Once()
}

func (f *signInHandlerFixture) expectGetSessionByID(sessionID string, session *models.Session, err error) {
	f.signIn.On("GetSessionByID", mock.Anything, sessionID).Return(session, err).Once()
}

func (f *signInHandlerFixture) expectGetUserByID(userID string, user *models.User, err error) {
	f.signIn.On("GetUserByID", mock.Anything, userID).Return(user, err).Once()
}

func TestSignInHandler_Handler(t *testing.T) {
	t.Parallel()

	errSignIn := errors.New("some error")
	errExistingUserLookup := errors.New("db unavailable")

	testCases := []struct {
		name                 string
		invalidJSON          bool
		actorID              string
		existingSessionID    string
		existingUserErr      error
		pluginConfig         types.EmailPasswordPluginConfig
		emailVerified        bool
		signInErr            error
		wantStatus           int
		wantMessage          string
		wantNoSessionContext bool
	}{
		{
			name:        "returns unprocessable entity for invalid json",
			invalidJSON: true,
			wantStatus:  http.StatusUnprocessableEntity,
		},
		{
			name:              "reuses existing session",
			actorID:           "user-1",
			existingSessionID: "session-1",
			wantStatus:        http.StatusOK,
		},
		{
			name:              "returns internal server error when existing session user lookup fails",
			actorID:           "user-1",
			existingSessionID: "session-1",
			existingUserErr:   errExistingUserLookup,
			wantStatus:        http.StatusInternalServerError,
			wantMessage:       "failed to get user for existing session",
		},
		{
			name:                 "returns unauthorized when sign in fails",
			signInErr:            errSignIn,
			wantStatus:           http.StatusUnauthorized,
			wantMessage:          errSignIn.Error(),
			wantNoSessionContext: true,
		},
		{
			name:          "signs in verified user when verification is required without resending verification email",
			pluginConfig:  types.EmailPasswordPluginConfig{RequireEmailVerification: true, SendEmailOnSignIn: true},
			emailVerified: true,
			wantStatus:    http.StatusOK,
		},
		{
			name:          "signs in unverified user when verification is not required without resending verification email",
			pluginConfig:  types.EmailPasswordPluginConfig{RequireEmailVerification: false, SendEmailOnSignIn: true},
			emailVerified: false,
			wantStatus:    http.StatusOK,
		},
		{
			name:                 "rejects unverified user when verification is required without resending verification email or creating a session",
			pluginConfig:         types.EmailPasswordPluginConfig{RequireEmailVerification: true, SendEmailOnSignIn: true},
			emailVerified:        false,
			signInErr:            constants.ErrEmailNotVerified,
			wantStatus:           http.StatusUnauthorized,
			wantMessage:          constants.ErrEmailNotVerified.Error(),
			wantNoSessionContext: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInHandlerFixture(t)
			fixture.handler.PluginConfig = tc.pluginConfig

			user := &models.User{ID: "user-1", Email: "user@example.com", EmailVerified: tc.emailVerified}
			session := &models.Session{ID: "session-1", UserID: "user-1", ExpiresAt: time.Now().Add(time.Hour)}

			var body []byte
			if tc.invalidJSON {
				body = []byte("{")
			} else {
				body = internaltests.MarshalToJSON(t, types.SignInRequest{Email: "user@example.com", Password: "password123"})
			}

			var actor *models.Actor
			if tc.actorID != "" {
				actor = &models.Actor{ID: tc.actorID, Type: models.ActorUser}
			}

			switch {
			case tc.existingSessionID != "":
				fixture.expectGetSessionByID(tc.existingSessionID, session, nil)
				if tc.existingUserErr != nil {
					fixture.expectGetUserByID("user-1", nil, tc.existingUserErr)
				} else {
					fixture.expectGetUserByID("user-1", user, nil)
				}
			case tc.invalidJSON:
			case tc.signInErr != nil:
				fixture.expectSignIn(nil, tc.signInErr)
			default:
				fixture.expectSignIn(&types.SignInResult{User: user, Session: session, SessionToken: "session-token"}, nil)
			}

			req, w, reqCtx := internaltests.NewHandlerRequestWithActor(t, http.MethodPost, "/email-password/sign-in", body, actor)
			if tc.existingSessionID != "" {
				reqCtx.Values[models.ContextSessionID.String()] = tc.existingSessionID
			}

			// WHEN
			fixture.handler.Handler().ServeHTTP(w, req)

			// THEN
			require.Equal(t, tc.wantStatus, reqCtx.ResponseStatus)
			if tc.wantMessage != "" {
				internaltests.AssertErrorMessage(t, reqCtx, tc.wantStatus, tc.wantMessage)
			}

			fixture.sendEmail.AssertNotCalled(t, "Send", mock.Anything, "user-1", mock.Anything)

			if tc.wantStatus == http.StatusOK {
				payload := internaltests.DecodeResponseJSON[types.SignInResponse](t, reqCtx)
				require.NotNil(t, payload.User)
				require.NotNil(t, payload.Session)
				assert.Equal(t, "user-1", payload.User.ID)
				assert.Equal(t, "session-1", payload.Session.ID)
				assert.Equal(t, tc.emailVerified, payload.User.EmailVerified)
			}

			if tc.existingSessionID == "" && tc.wantStatus == http.StatusOK {
				assert.Equal(t, "session-1", reqCtx.Values[models.ContextSessionID.String()])
				assert.Equal(t, "session-token", reqCtx.Values[models.ContextSessionToken.String()])
				assert.Equal(t, true, reqCtx.Values[models.ContextAuthSuccess.String()])
			}

			if tc.wantNoSessionContext {
				_, hasSessionID := reqCtx.Values[models.ContextSessionID.String()]
				assert.False(t, hasSessionID)
				_, hasSessionToken := reqCtx.Values[models.ContextSessionToken.String()]
				assert.False(t, hasSessionToken)
				assert.Nil(t, reqCtx.Actor)
			}
		})
	}
}
