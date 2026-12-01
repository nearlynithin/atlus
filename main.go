package main

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	"github.com/sceptix-club/atlus/Backend/globals"
	"github.com/sceptix-club/atlus/Backend/handlers"
	"github.com/sceptix-club/atlus/Backend/health"
	"github.com/sceptix-club/atlus/Backend/migrate"
)

func main() {

	if err := godotenv.Load(); err != nil {
		log.Print("No .env file found. Using process environment.")
	}
	globals.Hostname = os.Getenv("HOSTNAME")
	globals.Port = os.Getenv("PORT")
	globals.PublicURL = os.Getenv("PUBLIC_URL")

	handlers.InitDB()
	defer globals.DB.Close()

	if err := migrate.Run(context.Background(), globals.DB); err != nil {
		log.Fatal("Unable to run migrations: ", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	tpl := template.Must(template.New("").Funcs(template.FuncMap{
		"add":            func(a int, b int) int { return a + b },
		"formatDuration": handlers.FormatDuration,
	}).ParseGlob("static/*.html"))
	conf := handlers.InitOAuthConfig()
	lf := handlers.LoginFlow{Conf: conf}

	mux.HandleFunc("/", handlers.RootHandler(tpl))
	mux.HandleFunc("/healthz", health.Live)
	mux.HandleFunc("/readyz", health.Ready(globals.DB.Ping))
	mux.HandleFunc("/login/", lf.GithubLoginHandler)
	mux.HandleFunc("/logout/", handlers.GithubLogoutHandler)
	mux.HandleFunc("/github/callback/", lf.GithubCallbackHandler)
	mux.HandleFunc("/puzzles/{slug}", handlers.Authenticator(handlers.LevelHandler(tpl)))
	mux.HandleFunc("/inputs/{slug}", handlers.Authenticator(handlers.InputHandler))
	mux.HandleFunc("/submitAnswer/{slug}", handlers.Authenticator(handlers.SubmitAnswerHandler(tpl)))
	mux.HandleFunc("/leaderboard/", handlers.Authenticator(handlers.LeaderboardHandler(tpl)))
	mux.HandleFunc("/leaderboard/live/{slug}", handlers.LeaderboardLiveHandler(tpl))
	mux.HandleFunc("/profile", handlers.Authenticator(handlers.ProfileHandler(tpl)))
	mux.HandleFunc("/privacy", handlers.PrivacyHandler(tpl))

	fmt.Printf("Listening on %s:%s ...\n", globals.Hostname, globals.Port)
	log.Panic(http.ListenAndServe(":"+globals.Port, mux))
}
