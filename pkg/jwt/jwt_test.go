package jwt

import (
	"errors"
	"testing"
	"time"
)

func TestNewManager(t *testing.T) {
	tests := []struct {
		name       string
		secret     string
		accessTTL  time.Duration
		refreshTTL time.Duration
		wantErr    bool
	}{
		{name: "valid", secret: "secret-with-enough-bytes-1234567", accessTTL: 15 * time.Minute, refreshTTL: 7 * 24 * time.Hour, wantErr: false},
		{name: "empty secret", secret: "", accessTTL: 15 * time.Minute, refreshTTL: time.Hour, wantErr: true},
		{name: "short access", secret: "secret-with-enough-bytes-1234567", accessTTL: 30 * time.Second, refreshTTL: time.Hour, wantErr: true},
		{name: "refresh shorter", secret: "secret-with-enough-bytes-1234567", accessTTL: time.Hour, refreshTTL: 30 * time.Minute, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewManager(tt.secret, tt.accessTTL, tt.refreshTTL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewManager() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAccessRoundTrip(t *testing.T) {
	manager := newTestManager(t)
	token, err := manager.SignAccess(42)
	if err != nil {
		t.Fatalf("SignAccess() error = %v", err)
	}

	userID, err := manager.ParseAccess(token)
	if err != nil {
		t.Fatalf("ParseAccess() error = %v", err)
	}
	if userID != 42 {
		t.Fatalf("ParseAccess() = %d, want 42", userID)
	}
}

func TestRefreshRoundTrip(t *testing.T) {
	manager := newTestManager(t)
	token, err := manager.SignRefresh(7, "jti-1", "family-1")
	if err != nil {
		t.Fatalf("SignRefresh() error = %v", err)
	}

	userID, jti, familyID, err := manager.ParseRefresh(token)
	if err != nil {
		t.Fatalf("ParseRefresh() error = %v", err)
	}
	if userID != 7 || jti != "jti-1" || familyID != "family-1" {
		t.Fatalf("ParseRefresh() = %d %s %s", userID, jti, familyID)
	}
}

func TestTokenTypeCannotBeConfused(t *testing.T) {
	manager := newTestManager(t)
	refresh, err := manager.SignRefresh(7, "jti-1", "family-1")
	if err != nil {
		t.Fatalf("SignRefresh() error = %v", err)
	}

	if _, err := manager.ParseAccess(refresh); !errors.Is(err, errInvalidToken) {
		t.Fatalf("ParseAccess(refresh) error = %v, want errInvalidToken", err)
	}

	access, err := manager.SignAccess(7)
	if err != nil {
		t.Fatalf("SignAccess() error = %v", err)
	}
	if _, _, _, err := manager.ParseRefresh(access); !errors.Is(err, errInvalidToken) {
		t.Fatalf("ParseRefresh(access) error = %v, want errInvalidToken", err)
	}
}

func TestWrongSecretCannotVerify(t *testing.T) {
	first := newTestManager(t)
	second, err := NewManager("another-secret-with-enough-bytes", 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}

	token, err := first.SignAccess(1)
	if err != nil {
		t.Fatalf("SignAccess() error = %v", err)
	}
	if _, err := second.ParseAccess(token); !errors.Is(err, errInvalidToken) {
		t.Fatalf("ParseAccess() error = %v, want errInvalidToken", err)
	}
}

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	manager, err := NewManager("secret-with-enough-bytes-1234567", 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	return manager
}
