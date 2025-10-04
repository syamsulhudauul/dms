package config

import "time"

// Config represents the main configuration structure
type Config struct {
	SessionManagement SessionManagementConfig `json:"session_management"`
	AuthToolConfigs   []ToolConfig            `json:"auth_tool_configs"`
	Examples          []ToolConfig            `json:"examples"`
	MCPServerConfig   MCPServerSessionConfig  `json:"mcp_server_session_config"`
}

// SessionManagementConfig defines session management settings
type SessionManagementConfig struct {
	Description  string              `json:"description"`
	Architecture ArchitectureConfig  `json:"architecture"`
	RequiredAPIs []RequiredAPIConfig `json:"required_apis"`
}

// ArchitectureConfig defines the system architecture
type ArchitectureConfig struct {
	Flow    string `json:"flow"`
	Storage string `json:"storage"`
	Refresh string `json:"refresh"`
}

// RequiredAPIConfig defines required API endpoints
type RequiredAPIConfig struct {
	Purpose  string `json:"purpose"`
	Endpoint string `json:"endpoint"`
	Method   string `json:"method"`
}

// ToolConfig represents a tool configuration
type ToolConfig struct {
	Filename string     `json:"filename,omitempty"`
	Config   ToolDetail `json:"config"`
}

// ToolDetail contains the actual tool configuration
type ToolDetail struct {
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Method       string            `json:"method"`
	URL          string            `json:"url"`
	Headers      map[string]string `json:"headers,omitempty"`
	AuthRequired bool              `json:"auth_required"`
	AuthType     string            `json:"auth_type,omitempty"`
	Timeout      int               `json:"timeout"`
	ParamsSchema map[string]Param  `json:"params_schema,omitempty"`
	BodySchema   map[string]Param  `json:"body_schema,omitempty"`
}

// Param represents a parameter definition
type Param struct {
	Type        string      `json:"type"`
	Description string      `json:"description"`
	Required    bool        `json:"required"`
	Items       *ParamItems `json:"items,omitempty"`
}

// ParamItems represents array item definitions
type ParamItems struct {
	Type string `json:"type"`
}

// MCPServerSessionConfig defines MCP server session settings
type MCPServerSessionConfig struct {
	Description  string                 `json:"description"`
	Settings     SessionSettings        `json:"settings"`
	EnvVariables map[string]string      `json:"env_variables"`
}

// SessionSettings defines session-related settings
type SessionSettings struct {
	SessionCacheType            string `json:"session_cache_type"`
	SessionCacheTTL             int    `json:"session_cache_ttl"`
	RefreshBeforeExpirySeconds  int    `json:"refresh_before_expiry_seconds"`
	CleanupIntervalSeconds      int    `json:"cleanup_interval_seconds"`
	MaxSessionsPerAPIKey        int    `json:"max_sessions_per_apikey"`
}

// UserSession represents a user session
type UserSession struct {
	APIKey       string    `json:"api_key"`
	SessionToken string    `json:"session_token"`
	RefreshToken string    `json:"refresh_token"`
	UserID       string    `json:"user_id"`
	ExpiresAt    time.Time `json:"expires_at"`
	Permissions  []string  `json:"permissions"`
	CreatedAt    time.Time `json:"created_at"`
	LastUsed     time.Time `json:"last_used"`
}

// AuthResponse represents authentication response
type AuthResponse struct {
	SessionToken string   `json:"session_token"`
	ExpiresIn    int      `json:"expires_in"`
	RefreshToken string   `json:"refresh_token"`
	UserID       string   `json:"user_id"`
	Permissions  []string `json:"permissions"`
}

// ValidationResponse represents session validation response
type ValidationResponse struct {
	Valid       bool     `json:"valid"`
	UserID      string   `json:"user_id"`
	ExpiresAt   string   `json:"expires_at"`
	Permissions []string `json:"permissions"`
}