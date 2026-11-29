package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sceptix-club/atlus/Backend/globals"
)

func TestPublicURL(t *testing.T) {
	oldURL, oldHost, oldPort := globals.PublicURL, globals.Hostname, globals.Port
	t.Cleanup(func() {
		globals.PublicURL, globals.Hostname, globals.Port = oldURL, oldHost, oldPort
	})

	globals.Hostname, globals.Port = "localhost", "8000"

	globals.PublicURL = ""
	if got := publicURL(); got != "http://localhost:8000" {
		t.Fatalf("publicURL() = %q, want local fallback", got)
	}

	globals.PublicURL = "https://atlus.example.com/"
	if got := publicURL(); got != "https://atlus.example.com" {
		t.Fatalf("publicURL() = %q, want trailing slash trimmed", got)
	}
}

func TestSecureRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if secureRequest(req) {
		t.Fatal("plain HTTP request marked secure")
	}

	req.Header.Set("X-Forwarded-Proto", "https")
	if !secureRequest(req) {
		t.Fatal("proxied HTTPS request not marked secure")
	}
}
