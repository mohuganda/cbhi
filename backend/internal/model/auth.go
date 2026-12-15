package model

import "time"

type Principal struct {
	UserID   int64    `json:"user_id"`
	UserUUID string   `json:"user_uuid"`
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
	// Display names are returned with login and refresh results only; they are not part of the token.
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	// SessionID ties every token to a sign-in so it can be revoked; SessionExpiresAt caps token expiry.
	SessionID        string    `json:"-"`
	SessionExpiresAt time.Time `json:"-"`
	// Set from the database, never from the token.
	MustChangePassword bool `json:"must_change_password,omitempty"`
}

type LoginRequest struct {
	Identifier     string
	Password       string
	UserAgent      string
	ReplaceSession bool
}

// ActiveSession describes the open session that blocks a new sign-in.
type ActiveSession struct {
	Device       string    `json:"device"`
	UserAgent    string    `json:"-"`
	SignedInAt   time.Time `json:"signed_in_at"`
	LastActiveAt time.Time `json:"last_active_at"`
}

type LoginResult struct {
	AccessToken string    `json:"access_token"`
	TokenType   string    `json:"token_type"`
	ExpiresIn   int64     `json:"expires_in"`
	User        Principal `json:"user"`
}
