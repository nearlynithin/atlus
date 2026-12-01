package handlers

import (
	"html/template"
	"net/http"
)

func PrivacyHandler(tpl *template.Template) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		loggedIn := false
		if c, err := r.Cookie("session"); err == nil {
			_, err := getSessionData(r.Context(), c.Value)
			loggedIn = err == nil
		}
		if err := tpl.ExecuteTemplate(w, "base", map[string]any{"Privacy": true, "LoggedIn": loggedIn}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
}
