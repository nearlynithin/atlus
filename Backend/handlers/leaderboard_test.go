package handlers_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/handlers"
)

func TestLeaderboardLiveUnknownSlug(t *testing.T) {
	h := handlers.LeaderboardLiveHandler(testTemplate(t))

	req := httptest.NewRequest(http.MethodGet, "/leaderboard/live/nope", nil)
	req.SetPathValue("slug", "nope")
	rec := httptest.NewRecorder()

	h(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestLeaderboardTableFormatsTime(t *testing.T) {
	tpl := testTemplate(t)

	data := map[string]any{
		"FlashRune": []map[string]any{{
			"LevelId":   "1",
			"Username":  "atlus",
			"TimeTaken": 5*time.Hour + 5*time.Minute + 36*time.Second,
		}},
	}

	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "leaderboard-table", data); err != nil {
		t.Fatal(err)
	}

	got := buf.String()
	if !strings.Contains(got, "5h 05m 36s") {
		t.Fatalf("rendered time is not formatted:\n%s", got)
	}
	if strings.Contains(got, "5h5m36") {
		t.Fatalf("rendered raw Go duration:\n%s", got)
	}
}
