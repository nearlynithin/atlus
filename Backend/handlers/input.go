package handlers

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	pgx "github.com/jackc/pgx/v5"
	"github.com/sceptix-club/atlus/Backend/globals"
	"github.com/sceptix-club/atlus/Backend/store"
)

func InputHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "private, no-store")

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	slug := r.PathValue("slug")
	level, err := getLevelParam(slug)
	if err != nil {
		http.Error(w, "Invalid url request", http.StatusBadRequest)
		return
	}

	sdata := ctx.Value("sessionData").(globals.SessionData)

	if sdata.NextReleaseLevel <= level {
		http.Error(w, "Level is not released yet!\nPlease do not request this endpoint repeatedly", http.StatusForbidden)
		return
	}

	if level > sdata.CurrentLevel {
		http.Error(w, fmt.Sprintf("Level not unlocked yet, please complete level%d first", sdata.CurrentLevel), http.StatusForbidden)
		return
	}

	assignment, err := store.AssignmentForLevel(ctx, sdata.GithubID, level)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "Preparing your challenge", http.StatusConflict)
		return
	}
	if err != nil {
		log.Printf("failed to load assignment for level %d: %v", level, err)
		http.Error(w, "Something weird happened! :( please report this to sceptix@sjec.ac.in", http.StatusInternalServerError)
		return
	}

	switch assignment.Status {
	case "pending", "processing":
		http.Error(w, "Preparing your challenge", http.StatusConflict)
		return
	case "failed":
		http.Error(w, "Something weird happened! :( please report this to sceptix@sjec.ac.in", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, assignment.Input)
}

func getLevelParam(slug string) (int, error) {
	if !strings.HasPrefix(slug, "level") {
		return 0, errors.New("Invalid prefix on the slug")
	}

	levelStr := strings.TrimPrefix(slug, "level")
	level, err := strconv.Atoi(levelStr)
	if err != nil {
		return 0, err
	}

	return level, nil
}
