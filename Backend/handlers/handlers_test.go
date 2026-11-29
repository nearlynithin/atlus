package handlers_test

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sceptix-club/atlus/Backend/globals"
	"github.com/sceptix-club/atlus/Backend/handlers"
	"github.com/sceptix-club/atlus/Backend/testutil"
)

func testTemplate(t *testing.T) *template.Template {
	t.Helper()
	return template.Must(template.New("").Funcs(template.FuncMap{
		"add":            func(a, b int) int { return a + b },
		"formatDuration": handlers.FormatDuration,
	}).ParseGlob("../../static/*.html"))
}

func sessionRequest(method, target string, body *url.Values, githubID int64) *http.Request {
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, target, strings.NewReader(body.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	req.SetPathValue("slug", "level1")
	ctx := context.WithValue(req.Context(), "sessionData", globals.SessionData{
		GithubID:         githubID,
		Username:         "player",
		CurrentLevel:     1,
		NextReleaseLevel: 100,
	})
	return req.WithContext(ctx)
}

func seedUserAndPuzzle(t *testing.T, githubID int64, status, input, expected string) {
	t.Helper()
	pool := globals.DB
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO users (github_id, username) VALUES ($1, 'player')`, githubID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# Published puzzle', 'python', 'print(1)', NOW())
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO assignments (github_id, puzzle_version_id, seed, status, input, expected_output)
		VALUES ($1, 1, 42, $2, $3, $4)
	`, githubID, status, input, expected); err != nil {
		t.Fatal(err)
	}
}

func TestLevelHandlerPending(t *testing.T) {
	globals.DB = testutil.Pool(t)
	seedUserAndPuzzle(t, 7, "pending", "", "")
	tpl := testTemplate(t)

	rr := httptest.NewRecorder()
	handlers.LevelHandler(tpl)(rr, sessionRequest(http.MethodGet, "/puzzles/level1", nil, 7))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Preparing your challenge") {
		t.Fatalf("body missing pending state: %s", rr.Body.String())
	}
}

func TestLevelHandlerReadyRendersMarkdown(t *testing.T) {
	globals.DB = testutil.Pool(t)
	seedUserAndPuzzle(t, 8, "ready", "input-data", "answer-data")
	tpl := testTemplate(t)

	rr := httptest.NewRecorder()
	handlers.LevelHandler(tpl)(rr, sessionRequest(http.MethodGet, "/puzzles/level1", nil, 8))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Published puzzle") {
		t.Fatalf("body missing markdown: %s", rr.Body.String())
	}
}

func TestInputHandlerPrivateCache(t *testing.T) {
	globals.DB = testutil.Pool(t)
	seedUserAndPuzzle(t, 9, "ready", "input-data", "answer-data")

	rr := httptest.NewRecorder()
	handlers.InputHandler(rr, sessionRequest(http.MethodGet, "/inputs/level1", nil, 9))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if rr.Body.String() != "input-data" {
		t.Fatalf("body = %q", rr.Body.String())
	}
	if got := rr.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestInputHandlerPendingReturnsConflict(t *testing.T) {
	globals.DB = testutil.Pool(t)
	seedUserAndPuzzle(t, 11, "pending", "", "")

	rr := httptest.NewRecorder()
	handlers.InputHandler(rr, sessionRequest(http.MethodGet, "/inputs/level1", nil, 11))

	if rr.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rr.Code)
	}
}

func TestSubmitWrongAnswer(t *testing.T) {
	globals.DB = testutil.Pool(t)
	seedUserAndPuzzle(t, 12, "ready", "input-data", "answer-data")
	tpl := testTemplate(t)
	form := url.Values{"answer": {"wrong"}}

	rr := httptest.NewRecorder()
	handlers.SubmitAnswerHandler(tpl)(rr, sessionRequest(http.MethodPost, "/submitAnswer/level1", &form, 12))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "wrong answer") {
		t.Fatalf("body missing failure: %s", rr.Body.String())
	}
}

func TestSubmitCorrectAnswer(t *testing.T) {
	globals.DB = testutil.Pool(t)
	seedUserAndPuzzle(t, 13, "ready", "input-data", "answer-data")
	tpl := testTemplate(t)
	form := url.Values{"answer": {"answer-data"}}

	rr := httptest.NewRecorder()
	handlers.SubmitAnswerHandler(tpl)(rr, sessionRequest(http.MethodPost, "/submitAnswer/level1", &form, 13))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "right answer") {
		t.Fatalf("body missing success: %s", rr.Body.String())
	}

	var level int
	if err := globals.DB.QueryRow(context.Background(), `SELECT current_level FROM users WHERE github_id = 13`).Scan(&level); err != nil {
		t.Fatal(err)
	}
	if level != 2 {
		t.Fatalf("current_level = %d, want 2", level)
	}
}
