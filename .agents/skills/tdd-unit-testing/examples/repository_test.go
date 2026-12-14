package todos_test

// Repository tests use a REAL database — never mock the repository under test.
// This example is a standalone in-memory SQLite illustration of the CRUD
// shape. In real use, repository tests run against a real database (the
// same engine the code runs against) started and seeded by shared tests/
// helpers, with a fresh database per test.

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqliteshim"
)

// ================== TEST FIXTURE ==================

// setupTestDB creates an isolated in-memory SQLite database with Bun ORM.
// Each test gets its own database (named after the test) so parallel tests
// cannot collide; the database is closed via t.Cleanup.
func setupTestDB(t *testing.T) bun.IDB {
	t.Helper()

	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	sqldb, err := sql.Open(sqliteshim.ShimName, fmt.Sprintf("file:%s?mode=memory&cache=shared", name))
	require.NoError(t, err)

	db := bun.NewDB(sqldb)

	t.Cleanup(func() {
		db.Close()
	})

	db.RegisterModel((*repositoryTodo)(nil))

	_, err = db.NewCreateTable().Model((*repositoryTodo)(nil)).Exec(context.Background())
	require.NoError(t, err)

	return db
}

// repositoryTodo is the Bun model for this example (named distinctly from
// the handler example's Todo so the snippets stay self-contained).
type repositoryTodo struct {
	ID        string `bun:"id,pk"`
	Title     string `bun:"title"`
	Completed bool   `bun:"completed"`
}

// TodoRepository implements CRUD operations using Bun ORM.
type TodoRepository struct {
	db bun.IDB
}

func NewTodoRepository(db bun.IDB) *TodoRepository {
	return &TodoRepository{db: db}
}

func (r *TodoRepository) Create(ctx context.Context, title string) (string, error) {
	id := "todo-" + randomID()
	todo := &repositoryTodo{
		ID:        id,
		Title:     title,
		Completed: false,
	}

	_, err := r.db.NewInsert().Model(todo).Exec(ctx)
	if err != nil {
		return "", err
	}
	return id, nil
}

func (r *TodoRepository) GetByID(ctx context.Context, id string) (title string, completed bool, err error) {
	todo := new(repositoryTodo)
	err = r.db.NewSelect().Model(todo).Where("id = ?", id).Scan(ctx)
	if err != nil {
		return "", false, err
	}
	return todo.Title, todo.Completed, nil
}

func (r *TodoRepository) MarkComplete(ctx context.Context, id string) error {
	_, err := r.db.NewUpdate().Model((*repositoryTodo)(nil)).Set("completed = ?", true).Where("id = ?", id).Exec(ctx)
	return err
}

func randomID() string {
	// In real code, use the UUID library.
	return "abc123"
}

// ================== REAL DATABASE TESTS ==================

func TestTodoRepository_Create(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		title         string
		wantTitle     string
		wantCompleted bool
	}{
		{
			name:          "creates todo successfully",
			title:         "Learn Go testing",
			wantTitle:     "Learn Go testing",
			wantCompleted: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			repo := NewTodoRepository(setupTestDB(t))
			ctx := context.Background()

			// WHEN
			todoID, err := repo.Create(ctx, tc.title)

			// THEN
			require.NoError(t, err)
			require.NotEmpty(t, todoID)

			title, completed, err := repo.GetByID(ctx, todoID)
			require.NoError(t, err)
			assert.Equal(t, tc.wantTitle, title)
			assert.Equal(t, tc.wantCompleted, completed)
		})
	}
}

func TestTodoRepository_GetByID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		id      string
		wantErr error
	}{
		{
			name:    "returns error for missing todo",
			id:      "nonexistent",
			wantErr: sql.ErrNoRows,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			repo := NewTodoRepository(setupTestDB(t))

			// WHEN
			_, _, err := repo.GetByID(context.Background(), tc.id)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestTodoRepository_MarkComplete(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		title    string
		wantDone bool
	}{
		{
			name:     "marks todo complete",
			title:    "Fix bug",
			wantDone: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			repo := NewTodoRepository(setupTestDB(t))
			ctx := context.Background()

			todoID, err := repo.Create(ctx, tc.title)
			require.NoError(t, err)

			// WHEN
			err = repo.MarkComplete(ctx, todoID)

			// THEN
			require.NoError(t, err)

			_, completed, err := repo.GetByID(ctx, todoID)
			require.NoError(t, err)
			assert.Equal(t, tc.wantDone, completed)
		})
	}
}

// TestTodoRepository_TableDriven shows multiple create scenarios sharing one
// setup/assertion structure — the case table-driven tests are for.
func TestTodoRepository_TableDriven(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		title   string
		wantErr error
	}{
		{name: "simple title", title: "Read documentation"},
		{name: "long title", title: "This is a very long title that should still work fine"},
		// The DB allows an empty title; validation belongs to the service layer.
		{name: "empty title", title: ""},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			repo := NewTodoRepository(setupTestDB(t))
			ctx := context.Background()

			// WHEN
			todoID, err := repo.Create(ctx, tc.title)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
			require.NotEmpty(t, todoID)

			title, _, err := repo.GetByID(ctx, todoID)
			require.NoError(t, err)
			assert.Equal(t, tc.title, title)
		})
	}
}
