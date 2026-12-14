package todos_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type Todo struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// MockTodoUseCase simulates the use-case layer in examples. Handler tests
// mock the use case/service, never the handler's own dependencies by hand.
type MockTodoUseCase struct {
	mock.Mock
}

// GetByID returns the given todo by ID.
func (m *MockTodoUseCase) GetByID(ctx context.Context, id string) (Todo, error) {
	args := m.Called(ctx, id)
	return args.Get(0).(Todo), args.Error(1)
}

// GetTodoHandler is a minimal HTTP handler showing path-value access.
type GetTodoHandler struct {
	UseCase *MockTodoUseCase
}

func NewGetTodoHandler(useCase *MockTodoUseCase) *GetTodoHandler {
	return &GetTodoHandler{UseCase: useCase}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (h *GetTodoHandler) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		todoID := r.PathValue("todo_id")

		todo, err := h.UseCase.GetByID(r.Context(), todoID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"message": err.Error()})
			return
		}
		if todo.ID == "" {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "todo not found"})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{"todo": todo})
	}
}

// getTodoHandlerFixture assembles the handler with its mocked use case and
// verifies mock expectations in cleanup.
type getTodoHandlerFixture struct {
	handler *GetTodoHandler
	useCase *MockTodoUseCase
}

func newGetTodoHandlerFixture(t *testing.T) *getTodoHandlerFixture {
	t.Helper()

	fixture := &getTodoHandlerFixture{useCase: new(MockTodoUseCase)}
	fixture.handler = NewGetTodoHandler(fixture.useCase)

	t.Cleanup(func() {
		fixture.useCase.AssertExpectations(t)
	})

	return fixture
}

func (f *getTodoHandlerFixture) expectGetByID(todoID string, todo Todo, err error) {
	f.useCase.On("GetByID", mock.Anything, todoID).
		Return(todo, err).
		Once()
}

func TestGetTodoHandler(t *testing.T) {
	t.Parallel()

	// Declarative cases only: no setup callbacks. The mock is configured
	// from tc fields in GIVEN, assertions live in THEN.
	testCases := []struct {
		name       string
		todoID     string
		todo       Todo
		todoErr    error
		wantStatus int
		wantTitle  string
		wantMsg    string
	}{
		{
			name:       "returns todo",
			todoID:     "1",
			todo:       Todo{ID: "1", Title: "make coffee"},
			wantStatus: http.StatusOK,
			wantTitle:  "make coffee",
		},
		{
			name:       "returns not found for zero todo",
			todoID:     "2",
			wantStatus: http.StatusNotFound,
			wantMsg:    "todo not found",
		},
		{
			name:       "returns server error when use case fails",
			todoID:     "err",
			todoErr:    context.Canceled,
			wantStatus: http.StatusInternalServerError,
			wantMsg:    context.Canceled.Error(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newGetTodoHandlerFixture(t)
			fixture.expectGetByID(tc.todoID, tc.todo, tc.todoErr)

			request := httptest.NewRequest(http.MethodGet, "/todos/"+tc.todoID, nil)
			request.SetPathValue("todo_id", tc.todoID)
			recorder := httptest.NewRecorder()

			// WHEN
			fixture.handler.Handler()(recorder, request)

			// THEN
			require.Equal(t, tc.wantStatus, recorder.Code)
			assert.Equal(t, "application/json", recorder.Header().Get("Content-Type"))

			if tc.wantTitle != "" {
				var payload struct {
					Todo Todo `json:"todo"`
				}
				require.NoError(t, json.NewDecoder(recorder.Body).Decode(&payload))
				assert.Equal(t, tc.wantTitle, payload.Todo.Title)
				assert.Equal(t, tc.todoID, payload.Todo.ID)
			}
			if tc.wantMsg != "" {
				var payload struct {
					Message string `json:"message"`
				}
				require.NoError(t, json.NewDecoder(recorder.Body).Decode(&payload))
				assert.Equal(t, tc.wantMsg, payload.Message)
			}
		})
	}
}
