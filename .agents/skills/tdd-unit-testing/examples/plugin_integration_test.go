package todos_test

// Integration tests wire the real layers together (router → middleware →
// handler → use case → service → repository → test DB) and verify the
// interaction end-to-end. Keep them fewer than unit tests and focused on
// critical workflows. Assertions live in the test body — never in
// checkResponse-style callbacks hidden inside the table.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// todosFixture wires the real stack for integration tests. A real fixture
// would bootstrap the application against a test database, register routes,
// and expose a router plus seeding/auth helpers. Each test gets a fresh
// fixture via newTodosFixture(t) (with t.Helper() and t.Cleanup teardown).
type todosFixture struct {
	// Would contain: database, router, etc.
}

func newTodosFixture(t *testing.T) *todosFixture {
	t.Helper()

	// A real fixture would:
	// 1. Create the test database and its schema
	// 2. Initialize repositories, services, handlers
	// 3. Register routes on a router
	// 4. Register cleanup to close the DB / tear down the stack
	return &todosFixture{}
}

func (f *todosFixture) SeedUser(id, email string)    { /* insert user in DB */ }
func (f *todosFixture) AuthenticateAs(userID string) { /* set auth context */ }
func (f *todosFixture) JSONRequest(method, path string, body any) *httptest.ResponseRecorder {
	// In real code:
	// - Encode body as JSON, create the request, attach auth
	// - Serve it through the real router
	// - Return the recorder
	return httptest.NewRecorder()
}
func (f *todosFixture) CreateTodo(title string) string { return "" }

func TestCreateTodo(t *testing.T) {
	testCases := []struct {
		name            string
		seedUserID      string
		seedEmail       string
		authenticatedAs string
		payload         map[string]any
		wantStatus      int
		wantTitle       string
	}{
		{
			name:            "authenticated - creates todo successfully",
			seedUserID:      "alice",
			seedEmail:       "alice@example.com",
			authenticatedAs: "alice",
			payload:         map[string]any{"title": "Learn testing"},
			wantStatus:      http.StatusCreated,
			wantTitle:       "Learn testing",
		},
		{
			name:       "unauthenticated - returns 401",
			payload:    map[string]any{"title": "Learn testing"},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:            "invalid payload - returns validation error",
			seedUserID:      "charlie",
			seedEmail:       "charlie@example.com",
			authenticatedAs: "charlie",
			payload:         map[string]any{},
			wantStatus:      http.StatusBadRequest,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// GIVEN
			fixture := newTodosFixture(t)
			if tc.seedUserID != "" {
				fixture.SeedUser(tc.seedUserID, tc.seedEmail)
			}
			if tc.authenticatedAs != "" {
				fixture.AuthenticateAs(tc.authenticatedAs)
			}

			// WHEN
			w := fixture.JSONRequest(http.MethodPost, "/todos", tc.payload)

			// THEN
			require.Equal(t, tc.wantStatus, w.Code)

			if tc.wantTitle != "" {
				var response map[string]any
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
				assert.NotEmpty(t, response["id"])
				assert.Equal(t, tc.wantTitle, response["title"])
			}
		})
	}
}

func TestGetTodo(t *testing.T) {
	testCases := []struct {
		name            string
		seedUserID      string
		seedEmail       string
		authenticatedAs string
		createTodo      string
		path            string
		wantStatus      int
		wantTitle       string
	}{
		{
			name:            "authenticated - returns todo",
			seedUserID:      "alice",
			seedEmail:       "alice@example.com",
			authenticatedAs: "alice",
			createTodo:      "Read documentation",
			wantStatus:      http.StatusOK,
			wantTitle:       "Read documentation",
		},
		{
			name:       "unauthenticated - returns 401",
			path:       "/todos/todo-1",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:            "not found - returns 404",
			seedUserID:      "bob",
			seedEmail:       "bob@example.com",
			authenticatedAs: "bob",
			path:            "/todos/nonexistent-id",
			wantStatus:      http.StatusNotFound,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// GIVEN
			fixture := newTodosFixture(t)
			if tc.seedUserID != "" {
				fixture.SeedUser(tc.seedUserID, tc.seedEmail)
			}
			if tc.authenticatedAs != "" {
				fixture.AuthenticateAs(tc.authenticatedAs)
			}

			path := tc.path
			if tc.createTodo != "" {
				path = "/todos/" + fixture.CreateTodo(tc.createTodo)
			}

			// WHEN
			w := fixture.JSONRequest(http.MethodGet, path, nil)

			// THEN
			require.Equal(t, tc.wantStatus, w.Code)

			if tc.wantTitle != "" {
				var response map[string]any
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
				assert.Equal(t, tc.wantTitle, response["title"])
			}
		})
	}
}

func TestMarkComplete(t *testing.T) {
	testCases := []struct {
		name            string
		seedUsers       []struct{ id, email string }
		authenticatedAs string
		createTodo      string
		path            string
		requestAs       string
		wantStatus      int
	}{
		{
			name:            "success - marks todo complete",
			seedUsers:       []struct{ id, email string }{{id: "bob", email: "bob@example.com"}},
			authenticatedAs: "bob",
			createTodo:      "Fix bug",
			wantStatus:      http.StatusOK,
		},
		{
			name:       "unauthenticated - returns 401",
			path:       "/todos/todo-1/complete",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:            "not found - returns 404",
			seedUsers:       []struct{ id, email string }{{id: "alice", email: "alice@example.com"}},
			authenticatedAs: "alice",
			path:            "/todos/nonexistent-id/complete",
			wantStatus:      http.StatusNotFound,
		},
		{
			name:            "forbidden - marks other user's todo",
			seedUsers:       []struct{ id, email string }{{id: "alice", email: "alice@example.com"}, {id: "bob", email: "bob@example.com"}},
			authenticatedAs: "alice",
			createTodo:      "Alice's task",
			requestAs:       "bob",
			wantStatus:      http.StatusForbidden,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// GIVEN
			fixture := newTodosFixture(t)
			for _, user := range tc.seedUsers {
				fixture.SeedUser(user.id, user.email)
			}
			if tc.authenticatedAs != "" {
				fixture.AuthenticateAs(tc.authenticatedAs)
			}

			path := tc.path
			if tc.createTodo != "" {
				path = "/todos/" + fixture.CreateTodo(tc.createTodo) + "/complete"
			}
			if tc.requestAs != "" {
				fixture.AuthenticateAs(tc.requestAs)
			}

			// WHEN
			w := fixture.JSONRequest(http.MethodPut, path, nil)

			// THEN
			assert.Equal(t, tc.wantStatus, w.Code)
		})
	}
}
