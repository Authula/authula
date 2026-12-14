// These mocks and helpers illustrate the Todos domain. Mocks reused across
// packages belong in a shared tests/ folder (e.g. tests/mock_todo.go);
// only package-local helpers stay in the package's own _test.go files.

package todos_test

import (
	"context"
	"errors"

	"uuid"

	"github.com/stretchr/testify/mock"
)

// Sentinel errors: table-driven tests assert these with require.ErrorIs
// via a wantErr error field, never a wantErr bool.
var (
	ErrEmptyTitle   = errors.New("empty title")
	ErrTodoNotFound = errors.New("todo not found")
)

// newTestTodo is a domain factory (Level 2): a valid default Todo, fresh
// on every call. Use it only because the same default recurs; for one-off
// data, write the struct literal directly:
//
//	&Todo{ID: "todo-1", Title: "Buy milk"}
//
// Vary the default by assigning fields after construction:
//
//	todo := newTestTodo()
//	todo.Title = "Buy milk"
func newTestTodo() *Todo {
	return &Todo{
		ID:    uuid.NewString(),
		Title: "Write tests",
	}
}

// MockTodoService demonstrates mocking a service interface in tests.
// Use testify/mock to set up expectations and verify calls without real database access.
type MockTodoService struct {
	mock.Mock
}

// CreateTodo mocks the service method.
func (m *MockTodoService) CreateTodo(ctx context.Context, title string) (todoID string, err error) {
	args := m.Called(ctx, title)
	return args.String(0), args.Error(1)
}

// MarkTodoComplete mocks the service method.
func (m *MockTodoService) MarkTodoComplete(ctx context.Context, todoID string) error {
	args := m.Called(ctx, todoID)
	return args.Error(0)
}

// GetTodo mocks the service method.
func (m *MockTodoService) GetTodo(ctx context.Context, todoID string) (title string, completed bool, err error) {
	args := m.Called(ctx, todoID)
	return args.String(0), args.Bool(1), args.Error(2)
}

// MockTodoRepository demonstrates mocking a repository interface.
type MockTodoRepository struct {
	mock.Mock
}

// Create mocks repository insert.
func (m *MockTodoRepository) Create(ctx context.Context, title string) (todoID string, err error) {
	args := m.Called(ctx, title)
	return args.String(0), args.Error(1)
}

// GetByID mocks repository select.
func (m *MockTodoRepository) GetByID(ctx context.Context, todoID string) (title string, completed bool, err error) {
	args := m.Called(ctx, todoID)
	return args.String(0), args.Bool(1), args.Error(2)
}

// MarkComplete mocks repository update.
func (m *MockTodoRepository) MarkComplete(ctx context.Context, todoID string) error {
	args := m.Called(ctx, todoID)
	return args.Error(0)
}
