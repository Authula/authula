package todos_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TodoService is the minimal subject under test for this example: it
// validates input, then delegates to the repository. It is defined inline
// here so the example is self-contained; tests exercise it via a fixture.
type TodoService struct {
	repo *MockTodoRepository
}

func NewTodoService(repo *MockTodoRepository) *TodoService {
	return &TodoService{repo: repo}
}

func (s *TodoService) CreateTodo(ctx context.Context, title string) (string, error) {
	if title == "" {
		return "", ErrEmptyTitle
	}
	return s.repo.Create(ctx, title)
}

func (s *TodoService) GetTodo(ctx context.Context, todoID string) (string, bool, error) {
	return s.repo.GetByID(ctx, todoID)
}

// todoServiceFixture is a Level 3 package fixture: it assembles the subject
// and its dependencies, and verifies mock expectations in cleanup so test
// bodies never repeat AssertExpectations(t).
type todoServiceFixture struct {
	service *TodoService
	repo    *MockTodoRepository
}

func newTodoServiceFixture(t *testing.T) *todoServiceFixture {
	t.Helper()

	fixture := &todoServiceFixture{repo: new(MockTodoRepository)}
	fixture.service = NewTodoService(fixture.repo)

	t.Cleanup(func() {
		fixture.repo.AssertExpectations(t)
	})

	return fixture
}

// expectCreateSuccess is an individual-interaction expectation helper:
// explicit arguments and an exact invocation count.
func (f *todoServiceFixture) expectCreateSuccess(title, todoID string) {
	f.repo.On("Create", mock.Anything, title).
		Return(todoID, nil).
		Once()
}

func (f *todoServiceFixture) expectGetByIDSuccess(todoID, title string, completed bool) {
	f.repo.On("GetByID", mock.Anything, todoID).
		Return(title, completed, nil).
		Once()
}

func (f *todoServiceFixture) expectGetByIDFailure(todoID string) {
	f.repo.On("GetByID", mock.Anything, todoID).
		Return("", false, ErrTodoNotFound).
		Once()
}

// TestTodoService_CreateTodo demonstrates the standard: GIVEN/WHEN/THEN,
// a declarative table (no setup/check callbacks), testCases/tc naming,
// wantErr error asserted with require.ErrorIs, and a fresh fixture per subtest.
func TestTodoService_CreateTodo(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		title   string
		wantID  string
		wantErr error
	}{
		{name: "creates todo successfully", title: "Fix bug", wantID: "todo-111"},
		// Empty title is rejected by validation before the repository is
		// called, so no mock expectation is registered for this case.
		{name: "rejects empty title", title: "", wantErr: ErrEmptyTitle},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newTodoServiceFixture(t)
			if tc.wantErr == nil {
				fixture.expectCreateSuccess(tc.title, tc.wantID)
			}

			// WHEN
			todoID, err := fixture.service.CreateTodo(context.Background(), tc.title)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, todoID)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.wantID, todoID)
		})
	}
}

// TestTodoService_CreateTodo_EmptyTitle is a focused single-behaviour test
// for the validation contract: the repository must not be touched at all
// (fixture cleanup fails the test if any expectation is registered/called).
func TestTodoService_CreateTodo_EmptyTitle(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newTodoServiceFixture(t)

	// WHEN
	todoID, err := fixture.service.CreateTodo(context.Background(), "")

	// THEN
	require.ErrorIs(t, err, ErrEmptyTitle)
	assert.Empty(t, todoID)
}

func TestTodoService_GetTodo(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		todoID    string
		wantTitle string
		wantDone  bool
		wantErr   error
	}{
		{name: "returns existing todo", todoID: "todo-1", wantTitle: "Write tests"},
		{name: "returns error for missing todo", todoID: "todo-999", wantErr: ErrTodoNotFound},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newTodoServiceFixture(t)
			if tc.wantErr == nil {
				fixture.expectGetByIDSuccess(tc.todoID, tc.wantTitle, tc.wantDone)
			} else {
				fixture.expectGetByIDFailure(tc.todoID)
			}

			// WHEN
			title, completed, err := fixture.service.GetTodo(context.Background(), tc.todoID)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Empty(t, title)
				assert.False(t, completed)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.wantTitle, title)
			assert.Equal(t, tc.wantDone, completed)
		})
	}
}
