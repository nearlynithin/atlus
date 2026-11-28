package handlers

import (
	"context"
	"testing"

	"github.com/sceptix-club/atlus/Backend/globals"
	"github.com/sceptix-club/atlus/Backend/testutil"
)

func TestRepeatLoginCreatesOneUserSessionAndAssignment(t *testing.T) {
	globals.DB = testutil.Pool(t)
	ctx := context.Background()

	if _, err := globals.DB.Exec(ctx, `
		INSERT INTO puzzle_versions (level_id, version, question_md, language, source_code, published_at)
		VALUES (1, 1, '# One', 'python', 'print(1)', NOW())
	`); err != nil {
		t.Fatal(err)
	}

	user := globals.User{
		Github_id:    81,
		Username:     "repeat",
		Github_url:   "https://github.com/repeat",
		Avatar_url:   "avatar",
		Email:        "repeat@example.com",
		SessionToken: "first-session",
	}
	if err := addUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	if _, err := fetchUserByGithubID(ctx, user.Github_id); err != nil {
		t.Fatal(err)
	}
	if err := updateSessionToken(ctx, user.Github_id, "second-session"); err != nil {
		t.Fatal(err)
	}

	var users, sessions, assignments, outbox int
	if err := globals.DB.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM users WHERE github_id = 81),
			(SELECT count(*) FROM sessions WHERE github_id = 81),
			(SELECT count(*) FROM assignments WHERE github_id = 81),
			(SELECT count(*) FROM outbox o JOIN assignments a ON a.id = o.assignment_id WHERE a.github_id = 81)
	`).Scan(&users, &sessions, &assignments, &outbox); err != nil {
		t.Fatal(err)
	}
	if users != 1 || sessions != 1 || assignments != 1 || outbox != 1 {
		t.Fatalf("users=%d sessions=%d assignments=%d outbox=%d", users, sessions, assignments, outbox)
	}
}
