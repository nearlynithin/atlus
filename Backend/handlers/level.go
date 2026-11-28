package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"

	pgx "github.com/jackc/pgx/v5"
	"github.com/sceptix-club/atlus/Backend/globals"
	"github.com/sceptix-club/atlus/Backend/store"
	"github.com/yuin/goldmark"
)

func LevelHandler(tpl *template.Template) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		slug := r.PathValue("slug")
		level, err := getLevelParam(slug)
		if err != nil {
			globals.RenderInfoPage(tpl, w, true, map[string]any{
				"InvalidRequest": true,
			})
			return
		}

		sdata := ctx.Value("sessionData").(globals.SessionData)

		if sdata.NextReleaseLevel <= level {
			globals.RenderInfoPage(tpl, w, true, map[string]any{
				"NotReleased": true,
				"NextLevel":   sdata.NextReleaseLevel,
			})
			return
		}

		if level > sdata.CurrentLevel {
			globals.RenderInfoPage(tpl, w, true, map[string]any{
				"Locked":       true,
				"CurrentLevel": sdata.CurrentLevel,
			})
			return
		}

		newSlug := fmt.Sprintf("level%d", level)
		version, err := store.CurrentPuzzleVersion(ctx, level)
		if err != nil {
			globals.RenderInfoPage(tpl, w, true, map[string]any{
				"Unexpected": true,
			})
			log.Printf("failed to load puzzle version %s: %v", newSlug, err)
			return
		}

		assignment, err := store.AssignmentForLevel(ctx, sdata.GithubID, level)
		if errors.Is(err, pgx.ErrNoRows) {
			renderPendingLevel(tpl, w, newSlug)
			return
		}
		if err != nil {
			globals.RenderInfoPage(tpl, w, true, map[string]any{
				"Unexpected": true,
			})
			log.Printf("failed to load assignment %s: %v", newSlug, err)
			return
		}

		switch assignment.Status {
		case "pending", "processing":
			renderPendingLevel(tpl, w, newSlug)
			return
		case "failed":
			globals.RenderInfoPage(tpl, w, true, map[string]any{
				"Unexpected": true,
			})
			log.Printf("assignment %d failed", assignment.ID)
			return
		}

		var buf bytes.Buffer
		if err := goldmark.Convert([]byte(version.QuestionMD), &buf); err != nil {
			log.Printf("Cannot read markdown: %v", err)
			globals.RenderInfoPage(tpl, w, true, map[string]any{
				"Unexpected": true,
			})
			return
		}

		tpl.ExecuteTemplate(w, "level", map[string]any{
			"Level":    true,
			"LoggedIn": true,
			"Slug":     newSlug,
			"Puzzle":   template.HTML(buf.String()),
		})
	}
}

func renderPendingLevel(tpl *template.Template, w http.ResponseWriter, slug string) {
	tpl.ExecuteTemplate(w, "level", map[string]any{
		"Pending":  true,
		"LoggedIn": true,
		"Slug":     slug,
	})
}
