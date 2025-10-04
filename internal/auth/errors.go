package auth

import "errors"

var (
	// ErrSessionNotFound is returned when a session is not found
	ErrSessionNotFound = errors.New("session not found")
	
	// ErrSessionExpired is returned when a session has expired
	ErrSessionExpired = errors.New("session expired")
	
	// ErrInvalidAPIKey is returned when an API key is invalid
	ErrInvalidAPIKey = errors.New("invalid API key")
	
	// ErrAuthServiceUnavailable is returned when the auth service is unavailable
	ErrAuthServiceUnavailable = errors.New("auth service unavailable")
	
	// ErrInvalidToken is returned when a token is invalid
	ErrInvalidToken = errors.New("invalid token")
)