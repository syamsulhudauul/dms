package auth

import (
	"context"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/syamsulhudauul/dms/internal/config"
)

// SessionManager manages user sessions with automatic refresh
type SessionManager struct {
	sessions      sync.Map // map[apiKey]*config.UserSession
	authClient    *AuthClient
	refreshTicker *time.Ticker
	ctx           context.Context
	cancel        context.CancelFunc
	config        *config.SessionSettings
}

// NewSessionManager creates a new session manager
func NewSessionManager(authClient *AuthClient, settings *config.SessionSettings) *SessionManager {
	ctx, cancel := context.WithCancel(context.Background())
	
	sm := &SessionManager{
		authClient: authClient,
		ctx:        ctx,
		cancel:     cancel,
		config:     settings,
	}

	// Start background refresh goroutine
	sm.startRefreshWorker()

	return sm
}

// GetOrCreateSession gets an existing session or creates a new one
func (sm *SessionManager) GetOrCreateSession(apiKey string) (*config.UserSession, error) {
	// Check if session exists and is valid
	if sessionInterface, exists := sm.sessions.Load(apiKey); exists {
		session := sessionInterface.(*config.UserSession)
		
		// Update last used time
		session.LastUsed = time.Now()
		sm.sessions.Store(apiKey, session)
		
		// Check if session is still valid (not expired)
		if time.Now().Before(session.ExpiresAt) {
			return session, nil
		}
		
		// Session expired, try to refresh
		if refreshedSession, err := sm.refreshSession(session); err == nil {
			return refreshedSession, nil
		}
		
		// Refresh failed, remove expired session
		sm.sessions.Delete(apiKey)
	}

	// Create new session
	return sm.createNewSession(apiKey)
}

// createNewSession creates a new session for the given API key
func (sm *SessionManager) createNewSession(apiKey string) (*config.UserSession, error) {
	authResp, err := sm.authClient.CreateSession(sm.ctx, apiKey)
	if err != nil {
		return nil, err
	}

	session := &config.UserSession{
		APIKey:       apiKey,
		SessionToken: authResp.SessionToken,
		RefreshToken: authResp.RefreshToken,
		UserID:       authResp.UserID,
		ExpiresAt:    time.Now().Add(time.Duration(authResp.ExpiresIn) * time.Second),
		Permissions:  authResp.Permissions,
		CreatedAt:    time.Now(),
		LastUsed:     time.Now(),
	}

	sm.sessions.Store(apiKey, session)
	
	logrus.WithFields(logrus.Fields{
		"user_id": session.UserID,
		"api_key": apiKey[:8] + "...", // Log only first 8 chars for security
	}).Info("New session created")

	return session, nil
}

// refreshSession refreshes an existing session
func (sm *SessionManager) refreshSession(session *config.UserSession) (*config.UserSession, error) {
	authResp, err := sm.authClient.RefreshSession(sm.ctx, session.RefreshToken)
	if err != nil {
		return nil, err
	}

	// Update session with new tokens
	session.SessionToken = authResp.SessionToken
	session.RefreshToken = authResp.RefreshToken
	session.ExpiresAt = time.Now().Add(time.Duration(authResp.ExpiresIn) * time.Second)
	session.LastUsed = time.Now()

	sm.sessions.Store(session.APIKey, session)
	
	logrus.WithFields(logrus.Fields{
		"user_id": session.UserID,
		"api_key": session.APIKey[:8] + "...",
	}).Info("Session refreshed")

	return session, nil
}

// ValidateSession validates a session token
func (sm *SessionManager) ValidateSession(sessionToken string) (*config.UserSession, error) {
	// Find session by token
	var foundSession *config.UserSession
	sm.sessions.Range(func(key, value interface{}) bool {
		session := value.(*config.UserSession)
		if session.SessionToken == sessionToken {
			foundSession = session
			return false // Stop iteration
		}
		return true // Continue iteration
	})

	if foundSession == nil {
		return nil, ErrSessionNotFound
	}

	// Check if session is expired
	if time.Now().After(foundSession.ExpiresAt) {
		sm.sessions.Delete(foundSession.APIKey)
		return nil, ErrSessionExpired
	}

	// Update last used time
	foundSession.LastUsed = time.Now()
	sm.sessions.Store(foundSession.APIKey, foundSession)

	return foundSession, nil
}

// InvalidateSession removes a session
func (sm *SessionManager) InvalidateSession(apiKey string) error {
	if sessionInterface, exists := sm.sessions.Load(apiKey); exists {
		session := sessionInterface.(*config.UserSession)
		
		// Try to logout from auth service
		if err := sm.authClient.Logout(sm.ctx, session.SessionToken); err != nil {
			logrus.WithError(err).Warn("Failed to logout from auth service")
		}
		
		sm.sessions.Delete(apiKey)
		
		logrus.WithFields(logrus.Fields{
			"user_id": session.UserID,
			"api_key": apiKey[:8] + "...",
		}).Info("Session invalidated")
	}

	return nil
}

// startRefreshWorker starts a background worker to refresh sessions
func (sm *SessionManager) startRefreshWorker() {
	refreshInterval := time.Duration(sm.config.CleanupIntervalSeconds) * time.Second
	sm.refreshTicker = time.NewTicker(refreshInterval)

	go func() {
		for {
			select {
			case <-sm.ctx.Done():
				return
			case <-sm.refreshTicker.C:
				sm.refreshExpiringSessions()
				sm.cleanupExpiredSessions()
			}
		}
	}()
}

// refreshExpiringSessions refreshes sessions that are about to expire
func (sm *SessionManager) refreshExpiringSessions() {
	refreshBuffer := time.Duration(sm.config.RefreshBeforeExpirySeconds) * time.Second
	now := time.Now()

	sm.sessions.Range(func(key, value interface{}) bool {
		session := value.(*config.UserSession)
		
		// Check if session expires within the refresh buffer
		if now.Add(refreshBuffer).After(session.ExpiresAt) {
			if _, err := sm.refreshSession(session); err != nil {
				logrus.WithError(err).WithField("user_id", session.UserID).Warn("Failed to refresh session")
				// Remove failed session
				sm.sessions.Delete(key)
			}
		}
		
		return true // Continue iteration
	})
}

// cleanupExpiredSessions removes expired sessions
func (sm *SessionManager) cleanupExpiredSessions() {
	now := time.Now()
	expiredKeys := make([]interface{}, 0)

	sm.sessions.Range(func(key, value interface{}) bool {
		session := value.(*config.UserSession)
		
		// Check if session is expired
		if now.After(session.ExpiresAt) {
			expiredKeys = append(expiredKeys, key)
		}
		
		return true // Continue iteration
	})

	// Remove expired sessions
	for _, key := range expiredKeys {
		sm.sessions.Delete(key)
		logrus.WithField("api_key", key.(string)[:8]+"...").Info("Expired session cleaned up")
	}
}

// GetSessionCount returns the number of active sessions
func (sm *SessionManager) GetSessionCount() int {
	count := 0
	sm.sessions.Range(func(key, value interface{}) bool {
		count++
		return true
	})
	return count
}

// Shutdown gracefully shuts down the session manager
func (sm *SessionManager) Shutdown() {
	if sm.refreshTicker != nil {
		sm.refreshTicker.Stop()
	}
	sm.cancel()
	
	// Logout all active sessions
	sm.sessions.Range(func(key, value interface{}) bool {
		session := value.(*config.UserSession)
		if err := sm.authClient.Logout(context.Background(), session.SessionToken); err != nil {
			logrus.WithError(err).Warn("Failed to logout session during shutdown")
		}
		return true
	})
}