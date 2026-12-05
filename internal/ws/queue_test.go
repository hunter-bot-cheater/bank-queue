package ws

import (
	"net/http"
	"testing"
)

func TestOriginChecker(t *testing.T) {
	checker := OriginChecker([]string{"http://localhost:5173"})

	tests := []struct {
		name   string
		origin string
		want   bool
	}{
		{name: "non browser", origin: "", want: true},
		{name: "allowed", origin: "http://localhost:5173", want: true},
		{name: "unknown", origin: "http://evil.example", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := http.NewRequest(http.MethodGet, "/", nil)
			if err != nil {
				t.Fatalf("NewRequest() error = %v", err)
			}
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			if got := checker(r); got != tt.want {
				t.Fatalf("OriginChecker() = %v, want %v", got, tt.want)
			}
		})
	}
}
