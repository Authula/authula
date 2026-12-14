---
name: tdd-unit-testing
description: Write Go tests following one consistent standard — Red-Green-Refactor TDD, GIVEN/WHEN/THEN structure, declarative table-driven tests, layered fixtures, explicit testify/mock expectations, require/assert rules, and a real database for repository tests.
---

# TDD & Unit Testing

One consistent way to write every Go test. Create a universal **standard**, not a universal testing framework: every test follows the same logical structure, while each test still expresses its own behaviour clearly. A developer should open any `_test.go` file and immediately know where setup, execution, and assertions live.

All examples use a generic Todos domain (`TodoService`, `TodoHandler`, `TodoRepository`).

## When to use this skill

- Implementing a feature (write the test first)
- Adding or refactoring test coverage
- Testing handlers, services, use cases, repositories, or pure utilities
- Reviewing a test for consistency with this standard

## Non-negotiables

1. **Red-Green-Refactor**: failing test → implement → refactor.
2. **GIVEN → WHEN → THEN** (+ verified cleanup) in every test. Mandatory, not optional.
3. **Declarative table-driven tests** for similar scenarios. No `setup`/`check` callbacks in test-case structs.
4. **Fresh fixture per test** (per subtest). Never share mutable fixture or mock state, especially between parallel tests.
5. **Explicit mock expectations**, verified automatically via `t.Cleanup` in the fixture constructor.
6. **Consistent assertions**: `require` for prerequisites, `assert` for independent checks.
7. **Verify observable behaviour**: returned result, persisted changes, and meaningful side effects — not internal choreography.
8. **Real infrastructure at the right layer**: a real test database for repositories, mocks above it.
9. **Names describe behaviour** (`TestTodoService_CreateTodo`, subtest `"rejects empty title"`).
10. **Explicit test data**: populate models with direct struct literals by default. Use a small factory when the same default recurs.
11. **Reuse shared helpers/mocks** from a shared `tests/` folder — never reinvent or duplicate them per package.

## The standard test lifecycle

Every test follows the same sequence, whatever it tests (pure function, service, handler, repository, integration):

1. **GIVEN** — arrange subject, dependencies, fixtures, mock expectations
2. **WHEN** — execute exactly the one operation under test
3. **THEN** — assert returned result, errors, state changes, external interactions
4. **CLEANUP** — fixture cleanup verifies mock expectations and releases resources (`t.Cleanup`)

### Single test

```go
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
```

### Table-driven test

```go
func TestTodoService_CreateTodo(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		title   string
		wantID  string
		wantErr error
	}{
		{name: "creates todo successfully", title: "Fix bug", wantID: "todo-111"},
		{name: "rejects empty title", title: "", wantErr: ErrEmptyTitle},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newTodoServiceFixture(t)
			if tc.wantErr == nil {
				fixture.expectCreateSuccess(tc.title)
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
```

Rules visible above: `testCases`/`tc` naming, fixture created inside each subtest, expected errors as sentinel `error` values (`wantErr error`, never `wantErr bool`), assertions always in the test body.

## Naming conventions

| Element                  | Convention                                       | Example                                                 |
| ------------------------ | ------------------------------------------------ | ------------------------------------------------------- |
| Test function            | `Test<Type>_<Method>` (+ optional `_Scenario`)   | `TestTodoService_CreateTodo`, `TestTodoService_GetTodo_NotFound` |
| Subtest                  | Describes behaviour, lowercase phrase            | `"rejects empty title"`                                 |
| Fixture struct           | `<subject>Fixture`                               | `todoServiceFixture`, `todoHandlerFixture`              |
| Fixture constructor      | `new<Subject>Fixture(t)`                         | `newTodoServiceFixture(t)`                              |
| Fixture variable         | `fixture`                                        | `fixture := newTodoServiceFixture(t)`                   |
| Test-case collection     | `testCases`                                      | `testCases := []struct{...}`                            |
| Test-case variable       | `tc`                                             | `for _, tc := range testCases`                          |
| Expected error           | `wantErr error`                                  | `wantErr: ErrEmptyTitle`                                |
| Expected result          | `want` / `wantX`                                 | `wantID`, `wantStatus`, `wantTitle`                     |
| Mock expectation helpers | `expect<Operation>` / `expect<Operation>Failure` | `expectCreateSuccess()`, `expectGetByIDFailure()`       |
| Test-data factories      | `new<TestData>()` — struct literal when used once | `newTestTodo()`, `&Todo{ID: "todo-1", Title: "Buy milk"}` |

Test files sit alongside the code they test: `todo_service.go` → `todo_service_test.go`, `todo_handler.go` → `todo_handler_test.go`.

## Table-driven tests: rules

- **Declarative fields only**: inputs and expected outcomes (`name`, inputs, `want…`, `wantErr error`). Keep execution and assertions in one predictable place in the test body.
- **No callbacks in the table** (`setup func(...)`, `check func(...)`). Callbacks scatter setup and assertions, hide what a test does, and grow the struct into a mini-framework. Assertions hidden in callbacks also fail confusingly.
- **Split, don't force.** When scenarios differ materially in setup or assertions (e.g. creating a todo vs completing one vs looking up a missing todo), write separate focused test functions (`TestTodoService_CreateTodo`, `TestTodoService_MarkComplete`, `TestTodoService_GetTodo_NotFound`) instead of one overloaded table. Readability beats minimising test-function count.
- One behavioural contract per test case; test success **and** failure paths.
- Never use generic `wantErr bool` when a sentinel error exists — `require.ErrorIs` makes expected behaviour explicit.

## Assertions: `require` vs `assert`

| Situation                                                                                                            | Standard                               |
| -------------------------------------------------------------------------------------------------------------------- | -------------------------------------- |
| Failure means the test cannot continue (no error expected, nil check before dereference, decode prerequisite)       | `require` — stops the test immediately |
| Checking an expected error                                                                                           | `require.ErrorIs` (fatal branch)       |
| Checking an independent value/property                                                                               | `assert` — records failure, continues  |
| Checking several independent properties                                                                              | `assert`                               |

```go
todo, err := fixture.service.CreateTodo(ctx, "Fix bug")

require.NoError(t, err)   // prerequisite: cannot inspect result safely otherwise
require.NotEmpty(t, todo.ID)

assert.Equal(t, "Fix bug", todo.Title)
assert.False(t, todo.Completed)
```

For an expected failure, assert the failure **and** that no result/side effect leaked:

```go
require.ErrorIs(t, err, ErrEmptyTitle)
assert.Empty(t, todoID)
```

More rules:

- **Never ignore the returned value** (`_`) in a success case, and never silently discard errors — including inside mock `.Run(...)` callbacks. If a callback does fallible work (e.g. reading a request body), capture the error on the fixture (e.g. `fixture.readErr`) or report via `t.Errorf`, then assert in THEN.
- A successful service test verifies three things where applicable: **(1)** returned result, **(2)** persisted changes, **(3)** meaningful external side effects.
- Test observable outcomes (e.g. re-read the persisted todo and check its title/completed state) rather than merely "mock was called".

## Fixtures and helpers: three levels

Do not build one giant generic fixture. Layer helpers:

### Level 1 — Shared utilities (a shared `tests/` folder)

Cross-package test infrastructure that is genuinely reused — check there first, and add shared helpers there when a second package needs them:

- Mocks: `tests.MockTodoService`, `tests.MockTodoRepository` (`mock_todo.go`, one mock per interface)
- HTTP helpers: build an `httptest` request/recorder, decode a JSON response body, assert a response status/message
- Database helpers: start a test database, create its schema, seed rows
- Assertion helpers (with `t.Helper()`)

Shared helpers must not know about a specific subject under test. Production code never imports test infrastructure.

### Level 2 — Domain test data: struct literals first, small factories when repeated

Build test data with struct literals. The literal is explicit: the reader sees the data a test uses immediately.

For one-off test data, populate the model directly:

```go
todo := &Todo{
	ID:    "todo-1",
	Title: "Buy milk",
}
```

#### Repeated defaults: a small factory

When the same valid default recurs, extract a small factory that returns a fresh struct literal on every call (no shared mutable globals). If the factory only builds a value, it needs no `t *testing.T` parameter:

```go
func newTestTodo() *Todo {
	return &Todo{
		ID:    uuid.NewString(),
		Title: "Write tests",
	}
}
```

Vary the result by assigning fields directly after construction:

```go
todo := newTestTodo()
todo.Title = "Buy milk"
```

If one or two values are the meaningful variation at most call sites, a factory may take those as plain parameters:

```go
func newTestTodo(title string) *Todo {
	return &Todo{
		ID:    uuid.NewString(),
		Title: title,
	}
}
```

Keep any such parameter list short and meaningful. Beyond that, prefer the literal or direct field assignment.

#### Choosing the approach

| Scenario                                         | Approach                             |
| ------------------------------------------------ | ------------------------------------ |
| One-off test data                                | Struct literal                       |
| Repeated default model                           | Small factory function               |
| Slightly different test data                     | Factory + direct field modifications |
| Complex domain setup                             | Dedicated fixture/helper             |
| Optional constructor configuration in production | Functional options where justified   |

Test factories and fixtures exist to make tests easier to understand and keep the data under test visible. Introduce a factory when it genuinely removes duplication.

In production, use functional options for constructor configuration with many optional settings, or where evolution without breaking callers matters. In tests, pass a meaningful dependency to a fixture constructor as an explicit parameter, or set the field directly in GIVEN.

Pointer fields: where a `*T` value is needed, use Go's `new(expr)` (`new("Buy milk")`, `new(10)`, `new(true)`) — never hand-written `ptrString`/`Ptr[T]` helpers.

### Level 3 — Package-specific fixtures

Assemble the subject under test and its dependencies for one package. Standard shape:

```go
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
```

Fixture rules:

- Constructor calls `t.Helper()`, wires the subject, and registers **one** `t.Cleanup` that asserts every mock's expectations and closes resources (database, containers). Test bodies never repeat `AssertExpectations(t)` manually. Only register cleanup for mocks whose expectations must be verified — don't hide test-specific verification.
- **Direct fields, no pointer indirection**: `created *Todo`, `capturedTitle string` — never `created **Todo` or `capturedTitle *string` merely so a callback can mutate it. Mock `.Run(...)` callbacks close over the fixture and assign fields directly:

```go
repo.On("Create", mock.Anything, mock.Anything).
	Run(func(args mock.Arguments) {
		fixture.capturedTitle = args.String(1)
	}).
	Return("todo-111", nil).
	Once()
```

- One fixture builds one subject; keep its helpers package-local unless a second package genuinely needs them (then promote to Level 1/2).
- Captured arguments/results are asserted in THEN via `require.NotNil` (prerequisite) then `assert` on fields.

## Mocking standard (testify/mock only)

Do not introduce another mocking library. Standardise usage:

1. **Mock external dependencies, never the subject under test.** Service tests mock repositories and external dependencies; handler tests mock use cases/services; repository tests use a real database; pure unit tests usually need no mocks.
2. **Explicit expectations.** Prefer concrete arguments over permissive ones:

```go
// good
repo.On("GetByID", mock.Anything, todo.ID).Return(todo, nil).Once()
// avoid: anything-goes matches hide wrong-argument bugs; no .Once() where count matters
repo.On("GetByID", mock.Anything, mock.Anything).Return(todo, nil)
```

3. **Every configured expectation is verified** — via fixture `t.Cleanup` (`AssertExpectations`), automatically.

4. **Invocation counts**: `.Once()` for exactly-once operations, `.Times(n)` when the count is part of the contract. Don't demand exact counts for internal calls whose count isn't behavioural.

Expectation helpers, named by interaction, in three flavours:

```go
fixture.expectCreateSuccess(title)   // individual interaction
fixture.expectGetByIDFailure()       // precise failure point
fixture.expectSuccessfulCreate()     // scenario: composes individual helpers
```

Write individual `expectXxx` / `expectXxxFailure` helpers first, then compose scenario helpers (e.g. `expectSuccessfulCreate`) from them. Scenario helpers describe meaningful behaviour, not the service's internal call sequence — if every test must reproduce the full internal choreography (e.g. look up user → check permission → insert todo → publish event), tests break on harmless refactors and stop testing behaviour. Keep important dependencies/side effects visible in the test; don't hide _everything_ behind one enormous helper.

## Test layers: five categories, five templates

All layers follow GIVEN → WHEN → THEN; they differ in what is mocked vs real. Don't force one template on all of them.

### 1. Unit tests (pure logic)

Validation, calculations, transformations, formatting, business rules, utilities. No DB/network/services, minimal setup, table-driven by default, no mocks unless a real dependency exists.

```go
func TestValidateTodoTitle(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name    string
		title   string
		wantErr error
	}{
		{name: "accepts valid title", title: "Fix bug"},
		{name: "rejects empty title", title: "", wantErr: ErrEmptyTitle},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// WHEN
			err := validateTodoTitle(tc.title)
			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
```

### 2. Service / use-case tests (business workflows)

Default for business operations and multi-dependency orchestration (permissions, transactions, coordinating dependencies). One package fixture per test/subtest; mock repositories and external services; verify returned result, persisted state (e.g. re-read the todo or inspect captured arguments), and side effects; cover failure points explicitly. See `examples/todo_service_test.go`.

### 3. Handler tests (HTTP contracts)

Mock the use case/service layer. Use `httptest.NewRequest` / `httptest.NewRecorder` directly (or a shared helper from `tests/`), test real routing/middleware where relevant, and assert status, headers, and the decoded response body (`encoding/json`). See `examples/handler_test.go`.

### 4. Repository tests (real database — never mock the repository)

Use a **real test database** — the same database engine the code runs against in real use — started and schema-seeded by shared `tests/` helpers (e.g. a testcontainer), with a fresh, uniquely-seeded database/schema per test. A mocked repository can prove a service _requests_ a lookup; only a real DB proves the query actually returns the right row. If tests share one database, run them serially (e.g. `go test -p 1 ./repositories/todos/...`).

Test: insert/update/delete, query filters, sorting, pagination, transactions, unique/foreign-key constraints, soft deletion, row locking, DB-specific behaviour. See `examples/repository_test.go` for the CRUD shape. Use unique IDs/data per test so parallel tests cannot collide.

### 5. Integration tests (wired layers together)

HTTP → router → middleware → handler → use case → service → repository → test database. Verify interactions between real components; keep them fewer than unit tests and focused on critical workflows (e.g. authentication, end-to-end routes). Fixtures seed users/data and authenticate requests. See `examples/plugin_integration_test.go`. Prefer the lowest layer that proves the behaviour.

## Parallelism and isolation

`t.Parallel()` at both the top-level test and each subtest — **when safe**:

| Test type                                   | Parallel?                                                                                      |
| ------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| Pure unit tests                             | Yes                                                                                            |
| Service/handler tests with isolated mocks   | Yes                                                                                            |
| Repository tests sharing a database         | Only with proper isolation (unique IDs/data, isolated database/schema per test, or serial `-p 1`) |
| Tests mutating shared global/external state | No, unless fully isolated                                                                      |

Hard rules: every parallel test owns its mutable state; never share mocks, fixtures, or package-level mutable test data; never depend on execution order; deterministic data (no wall-clock/network dependence); clean up with `t.Cleanup()`. Nested parallel subtests are fine precisely because each builds its own fixture.

## Directory layout

Keep tests next to the code; keep shared infrastructure in a shared `tests/` folder. Adapt names to the project at hand — don't restructure a project just to match this tree — and never create import cycles (production code never imports test infrastructure).

```
project/
├── services/todos/        todo_service.go, todo_service_test.go
├── handlers/todos/        todo_handler.go, todo_handler_test.go
├── repositories/todos/    todo_repository.go, todo_repository_test.go
└── tests/                 shared test infrastructure
    ├── mock_todo.go       testify mocks, one per interface
    ├── http_helpers.go    test request/response helpers
    ├── factories.go       newTestTodo and other domain factories
    └── database.go        start test database, create schema, seed data
```

## Anti-patterns — prohibited

| Anti-pattern                                                                     | Why                                                       | Do instead                                                                     |
| -------------------------------------------------------------------------------- | --------------------------------------------------------- | ------------------------------------------------------------------------------ |
| No GIVEN/WHEN/THEN structure                                                     | Inconsistent readability                                  | Standard lifecycle, labelled sections                                          |
| Callback-heavy tables (`setup:`/`check:` funcs)                                  | Logic scattered/hidden; table becomes a framework         | Declarative fields; assertions in THEN                                         |
| Pointer-to-pointer fixture fields (`**Todo`, `*string` capture fields)           | Needless complexity                                       | Direct fields; `.Run` closes over fixture                                      |
| `wantErr bool`                                                                   | Expected behaviour implicit                               | `wantErr error` + `require.ErrorIs`                                            |
| Ignoring returned values or errors (`_`, discarded `err`)                        | Incomplete verification; hidden failures                  | Assert the return contract; handle every error, incl. in `.Run`                |
| `tt`/`tests`/`testCase` naming drift                                             | Harder to scan                                            | `testCases` / `tc` everywhere                                                  |
| Overly permissive mocks (`mock.Anything` for meaningful args, missing `.Once()`) | False confidence                                          | Explicit arguments and counts                                                  |
| One mega-helper encoding the whole call sequence                                 | Brittle to refactors; tests implementation, not behaviour | Individual `expectXxx` helpers composed into scenarios                         |
| Repeating `AssertExpectations(t)` in every test body                             | Forgettable boilerplate                                   | Fixture `t.Cleanup`                                                            |
| Shared mutable fixtures/mocks/globals                                            | Parallel interference, order dependence                   | Fresh fixture per test                                                         |
| Giant fixture constructors / long positional parameter lists                     | Setup nobody can read; every variation needs a new parameter or factory variant | Layered fixtures; explicit parameters for meaningful dependencies, direct field assignment for the rest |
| Mocking the repository in repository tests                                       | Proves nothing about queries/DB behaviour                 | Real test database                                                             |
| Assertions hidden in mock callbacks                                              | Confusing failures                                        | Capture on fixture; assert in THEN                                             |
| Testing only the happy path                                                      | Weak failure handling                                     | Success, validation, dependency-failure, permission, not-found, boundary cases |
| Everything via integration tests                                                 | Slow, hard to debug                                       | Lowest layer that proves the behaviour                                         |
| Arbitrary coverage % targets (e.g. "90% everywhere")                             | Executing lines ≠ verifying behaviour                     | Behavioural coverage (below)                                                   |

## Behavioural coverage, not line coverage

Aim for: success scenarios, validation failures, dependency failures, permission failures, missing resources, boundary conditions, state changes, transactional behaviour. A test that executes every line but verifies nothing meaningful is not a good test.

## Enforcement

Documentation drifts without enforcement. In CI (or the project's equivalent quality gate), run at minimum:

```bash
gofmt -l .
go vet ./...
golangci-lint run
go test ./...
```

Candidate linters to enable **incrementally** in golangci-lint — configure them around these conventions and fix violations as you touch files; don't enable everything blindly: `paralleltest` (missing `t.Parallel`), `thelper` (`t.Helper()` in helpers), `testifylint` (consistent testify usage), `tparallel` (parallel misuse), `gocritic`.

Code-review checklist for any test change: GIVEN/WHEN/THEN present? Declarative `testCases`/`tc`? `wantErr error`? Fresh fixture + cleanup-verified mocks? Test data explicit (struct literal by default, small factory when a default repeats)? `require`/`assert` used per the table? Returned + persisted + side effects asserted? Parallel-safe? Right layer (real database for repositories)?

## Migration: adopt incrementally

Do **not** rewrite every existing test up front. Phases:

1. **Standards** — this skill is the agreed methodology.
2. **Shared infrastructure** — build the shared `tests/` folder (mocks, factories, helpers) as needed.
3. **Reference implementations** — converge one package per layer (a utility, `TodoService`, `TodoHandler`, `TodoRepository`) on this standard.
4. **Gradual migration + enforcement** — refactor touched tests opportunistically; enable linters incrementally.

## Example files (Todos domain)

Self-contained, illustrative patterns:

- `test_helpers.go` — `MockTodoService`/`MockTodoRepository`, sentinel errors (`ErrEmptyTitle`, `ErrTodoNotFound`), plain `newTestTodo` struct-literal factory
- `todo_service_test.go` — service tests: fixture + cleanup, declarative table, `require.ErrorIs`, focused single-behaviour test
- `handler_test.go` — handler fixture, `httptest` request/recorder, status/body assertions
- `repository_test.go` — real-database CRUD shape with an isolated in-memory database
- `plugin_integration_test.go` — end-to-end route tests with a wiring fixture, no callback assertions

## Common mistakes

1. Writing implementation before the failing test (breaks Red-Green-Refactor)
2. Multiple behaviours asserted in one undifferentiated test
3. Reaching for a real database in service/unit tests, or mocks in repository tests
4. Skipping error, edge, and failure-path cases
5. Continuing to dereference values after a failed prerequisite (use `require`)
6. Duplicating a helper/mock that already exists in the shared `tests/` folder — check first, reuse or extend there

## Quick commands

```bash
go test ./...                                # all tests
go test -race ./...                          # with race detector
go test -run TestTodoService_CreateTodo ./...  # one test by name
go test -count=1 -p 1 ./repositories/todos/... # repository tests, serial against a shared DB
go test -coverprofile=coverage.out ./...     # with coverage
go tool cover -func=coverage.out
```
