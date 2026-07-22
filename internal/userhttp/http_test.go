package userhttp

import "testing"

func TestValidateCreate(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		pw      string
		role    string
		wantErr string
	}{
		{"ok", "a@example.com", "long-enough-pw", "viewer", ""},
		{"no email", "", "long-enough-pw", "viewer", "email is required"},
		{"no at sign", "nope", "long-enough-pw", "viewer", "email is required"},
		{"short password", "a@example.com", "short", "viewer", "password must be at least 8 characters"},
		{"bad role", "a@example.com", "long-enough-pw", "root", "role must be one of admin, operator, viewer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateCreate(tt.email, tt.pw, tt.role)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.wantErr {
				t.Errorf("validateCreate = %q, want %q", got, tt.wantErr)
			}
		})
	}
}
