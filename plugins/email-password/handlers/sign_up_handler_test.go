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
	handlertests "github.com/Authula/authula/plugins/email-password/handlers/tests"
	plugintests "github.com/Authula/authula/plugins/email-password/tests"
	"github.com/Authula/authula/plugins/email-password/types"
)

const (
	signUpHandlerTestBody  = `{"name":"Jane","email":"jane@example.com","password":"password123"}`
	signUpHandlerUserID    = "user-1"
	signUpHandlerSessionID = "session-1"
	signUpHandlerToken     = "session-token"
)

type signUpHandlerFixture struct {
	handler   *SignUpHandler
	signUp    *plugintests.MockSignUpUseCase
	sendEmail *plugintests.MockSendEmailVerificationUseCase
	logger    *handlertests.MockLogger
}

func newSignUpHandlerFixture(t *testing.T, pluginConfig types.EmailPasswordPluginConfig) *signUpHandlerFixture {
	t.Helper()

	fixture := &signUpHandlerFixture{
		signUp:    &plugintests.MockSignUpUseCase{},
		sendEmail: &plugintests.MockSendEmailVerificationUseCase{},
		logger:    &handlertests.MockLogger{},
	}
	fixture.handler = &SignUpHandler{
		Logger:                       fixture.logger,
		Config:                       &models.Config{Session: models.SessionConfig{ExpiresIn: time.Hour}},
		PluginConfig:                 pluginConfig,
		SignUpUseCase:                fixture.signUp,
		SendEmailVerificationUseCase: fixture.sendEmail,
	}

	t.Cleanup(func() {
		fixture.signUp.AssertExpectations(t)
		fixture.sendEmail.AssertExpectations(t)
		fixture.logger.AssertExpectations(t)
	})

	return fixture
}

func (f *signUpHandlerFixture) expectSignUpSuccess(result *types.SignUpResult) {
	f.signUp.On("SignUp", mock.Anything, "Jane", "jane@example.com", "password123", (*string)(nil), mock.Anything, (*string)(nil), mock.Anything, mock.Anything).
		Return(result, nil).Once()
}

func (f *signUpHandlerFixture) expectSignUpFailure(err error) {
	f.signUp.On("SignUp", mock.Anything, "Jane", "jane@example.com", "password123", (*string)(nil), mock.Anything, (*string)(nil), mock.Anything, mock.Anything).
		Return((*types.SignUpResult)(nil), err).Once()
}

func TestSignUpHandler(t *testing.T) {
	t.Parallel()

	errSignUp := errors.New("some error")

	testCases := []struct {
		name               string
		body               string
		pluginConfig       types.EmailPasswordPluginConfig
		signUpErr          error
		expectSignUpCall   bool
		resultHasSession   bool
		resultSessionToken string
		wantStatus         int
		wantSessionContext bool
		wantMessage        string
	}{
		{
			name:       "rejects invalid JSON without calling the use case",
			body:       "{",
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:             "returns forbidden when the use case fails",
			body:             signUpHandlerTestBody,
			signUpErr:        errSignUp,
			expectSignUpCall: true,
			wantStatus:       http.StatusForbidden,
			wantMessage:      errSignUp.Error(),
		},
		{
			name:             "creates user without session context when the result has no session",
			body:             signUpHandlerTestBody,
			pluginConfig:     types.EmailPasswordPluginConfig{AutoSignIn: false},
			expectSignUpCall: true,
			wantStatus:       http.StatusCreated,
		},
		{
			name:               "sets session context when the result has a session and token",
			body:               signUpHandlerTestBody,
			pluginConfig:       types.EmailPasswordPluginConfig{AutoSignIn: false},
			expectSignUpCall:   true,
			resultHasSession:   true,
			resultSessionToken: signUpHandlerToken,
			wantStatus:         http.StatusCreated,
			wantSessionContext: true,
		},
		{
			name:             "suppresses session context when auto sign in is configured but the session was not minted",
			body:             signUpHandlerTestBody,
			pluginConfig:     types.EmailPasswordPluginConfig{AutoSignIn: true, RequireEmailVerification: true},
			expectSignUpCall: true,
			wantStatus:       http.StatusCreated,
		},
		{
			name:             "suppresses session context when the session token is empty",
			body:             signUpHandlerTestBody,
			pluginConfig:     types.EmailPasswordPluginConfig{AutoSignIn: true},
			expectSignUpCall: true,
			resultHasSession: true,
			wantStatus:       http.StatusCreated,
		},
		{
			name:               "sets session context when verification is required but the result carries a session",
			body:               signUpHandlerTestBody,
			pluginConfig:       types.EmailPasswordPluginConfig{AutoSignIn: true, RequireEmailVerification: true},
			expectSignUpCall:   true,
			resultHasSession:   true,
			resultSessionToken: signUpHandlerToken,
			wantStatus:         http.StatusCreated,
			wantSessionContext: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignUpHandlerFixture(t, tc.pluginConfig)

			if tc.expectSignUpCall {
				result := &types.SignUpResult{
					User: &models.User{ID: signUpHandlerUserID, Email: "jane@example.com"},
				}
				if tc.resultHasSession {
					result.Session = &models.Session{ID: signUpHandlerSessionID, UserID: signUpHandlerUserID}
				}
				result.SessionToken = tc.resultSessionToken

				if tc.signUpErr != nil {
					fixture.expectSignUpFailure(tc.signUpErr)
				} else {
					fixture.expectSignUpSuccess(result)
				}
			}

			req, w, reqCtx := internaltests.NewHandlerRequest(t, http.MethodPost, "/email-password/sign-up", []byte(tc.body), nil)

			// WHEN
			fixture.handler.Handler().ServeHTTP(w, req)

			// THEN
			assert.Equal(t, tc.wantStatus, reqCtx.ResponseStatus)

			if tc.wantMessage != "" {
				payload := internaltests.DecodeResponseJSON[struct {
					Message string `json:"message"`
				}](t, reqCtx)
				assert.Equal(t, tc.wantMessage, payload.Message)
				assert.Nil(t, reqCtx.Actor)
				assert.NotContains(t, reqCtx.Values, models.ContextSessionID.String())
				return
			}
			if !tc.expectSignUpCall {
				assert.NotContains(t, reqCtx.Values, models.ContextSessionID.String())
				return
			}

			require.NotNil(t, reqCtx.Actor)
			assert.Equal(t, signUpHandlerUserID, reqCtx.Actor.ID)
			assert.Equal(t, models.ActorUser, reqCtx.Actor.Type)

			payload := internaltests.DecodeResponseJSON[types.SignUpResponse](t, reqCtx)
			require.NotNil(t, payload.User)
			assert.Equal(t, signUpHandlerUserID, payload.User.ID)
			if tc.resultHasSession {
				require.NotNil(t, payload.Session)
				assert.Equal(t, signUpHandlerSessionID, payload.Session.ID)
			} else {
				assert.Nil(t, payload.Session)
			}

			if tc.wantSessionContext {
				assert.Equal(t, signUpHandlerSessionID, reqCtx.Values[models.ContextSessionID.String()])
				assert.Equal(t, signUpHandlerToken, reqCtx.Values[models.ContextSessionToken.String()])
				assert.Equal(t, true, reqCtx.Values[models.ContextAuthSuccess.String()])
			} else {
				assert.NotContains(t, reqCtx.Values, models.ContextSessionID.String())
				assert.NotContains(t, reqCtx.Values, models.ContextSessionToken.String())
				assert.NotContains(t, reqCtx.Values, models.ContextAuthSuccess.String())
			}
		})
	}
}

func TestSignUpHandler_SendEmailVerificationOnSignUp(t *testing.T) {
	t.Parallel()

	errSend := errors.New("smtp unavailable")

	testCases := []struct {
		name         string
		sendErr      error
		wantLogError bool
	}{
		{name: "sends verification email after sign up"},
		{name: "logs error when sending verification email fails", sendErr: errSend, wantLogError: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignUpHandlerFixture(t, types.EmailPasswordPluginConfig{
				RequireEmailVerification: true,
				SendEmailOnSignUp:        true,
				AutoSignIn:               true,
			})
			fixture.expectSignUpSuccess(&types.SignUpResult{
				User: &models.User{ID: signUpHandlerUserID, Email: "jane@example.com"},
			})

			sent := make(chan struct{})
			fixture.sendEmail.On("Send", mock.Anything, signUpHandlerUserID, (*string)(nil)).
				Return(tc.sendErr).
				Run(func(mock.Arguments) { close(sent) }).
				Once()

			logged := make(chan struct{})
			if tc.wantLogError {
				fixture.logger.On("Error", "failed to send email", mock.Anything).
					Run(func(mock.Arguments) { close(logged) }).
					Once()
			}

			body := internaltests.MarshalToJSON(t, types.SignUpRequest{Name: "Jane", Email: "jane@example.com", Password: "password123"})
			req, w, reqCtx := internaltests.NewHandlerRequest(t, http.MethodPost, "/email-password/sign-up", body, nil)

			// WHEN
			fixture.handler.Handler().ServeHTTP(w, req)

			// THEN
			handlertests.WaitForSignal(t, sent)
			if tc.wantLogError {
				handlertests.WaitForSignal(t, logged)
			}

			assert.Equal(t, http.StatusCreated, reqCtx.ResponseStatus)
			require.NotNil(t, reqCtx.Actor)
			assert.Equal(t, signUpHandlerUserID, reqCtx.Actor.ID)
			assert.NotContains(t, reqCtx.Values, models.ContextSessionID.String())
			assert.NotContains(t, reqCtx.Values, models.ContextSessionToken.String())
			assert.NotContains(t, reqCtx.Values, models.ContextAuthSuccess.String())
		})
	}
}
