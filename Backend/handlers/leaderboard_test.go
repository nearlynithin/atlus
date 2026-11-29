package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
