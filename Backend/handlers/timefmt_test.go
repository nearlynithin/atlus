package handlers_test

import (
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/handlers"
)

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{0, "0s"},
		{36 * time.Second, "36s"},
		{5*time.Minute + 6*time.Second, "5m 06s"},
		{5*time.Hour + 5*time.Minute + 36*time.Second, "5h 05m 36s"},
		{2*24*time.Hour + 3*time.Hour + 4*time.Minute + 5*time.Second, "2d 03h 04m 05s"},
		{-time.Second, "0s"},
	}

	for _, c := range cases {
		if got := handlers.FormatDuration(c.in); got != c.want {
			t.Errorf("FormatDuration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFormatAgo(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{30 * time.Second, "30 seconds"},
		{time.Minute, "1 minute"},
		{3 * time.Minute, "3 minutes"},
		{time.Hour, "1 hour"},
		{5 * time.Hour, "5 hours"},
		{48 * time.Hour, "2 days"},
	}

	for _, c := range cases {
		if got := handlers.FormatAgo(c.in); got != c.want {
			t.Errorf("FormatAgo(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
