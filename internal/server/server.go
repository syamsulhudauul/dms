package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
	"github.com/syamsulhudauul/dms/internal/auth"
	"github.com/syamsulhudauul/dms/internal/config"
)

// MCPServer represents the main MCP server
type MCPServer struct {
	config         *config.Config
	sessionManager *auth.SessionManager
	authClient     *auth.AuthClient
	upgrader       websocket.Upgrader
	executor       *APIExecutor
}

// NewMCPServer creates a new MCP server instance
func NewMCPServer(cfg *config.Config) (*MCPServer, error) {
	// Get auth service URL from environment or config
	authServiceURL := os.Getenv("AUTH_SERVICE_URL")
	if authServiceURL == "" {
		authServiceURL = "https://api.yourstore.com/v1"
	}

	// Create auth client
	authClient := auth.NewAuthClient(authServiceURL, "mcp-server")

	// Create session manager
	sessionManager := auth.NewSessionManager(authClient, &cfg.MCPServerConfig.Settings)

	// Create API executor
	executor := NewAPIExecutor(sessionManager)

	// Configure WebSocket upgrader
	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			// In production, implement proper origin checking
			return true
		},
	}

	return &MCPServer{
		config:         cfg,
		sessionManager: sessionManager,
		authClient:     authClient,
		upgrader:       upgrader,
		executor:       executor,
	}, nil
}

// Start starts the MCP server
func (s *MCPServer) Start(ctx context.Context, port string) error {
	mux := http.NewServeMux()

	// MCP WebSocket endpoint
	mux.HandleFunc("/mcp", s.handleMCPConnection)

	// Health check endpoint
	mux.HandleFunc("/health", s.handleHealth)

	// Tools listing endpoint
	mux.HandleFunc("/tools", s.handleToolsListHTTP)

	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	// Start server in goroutine
	go func() {
		logrus.WithField("port", port).Info("Starting MCP server")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logrus.WithError(err).Error("Server error")
		}
	}()

	// Wait for context cancellation
	<-ctx.Done()

	// Graceful shutdown
	return server.Shutdown(context.Background())
}

// Shutdown gracefully shuts down the server
func (s *MCPServer) Shutdown(ctx context.Context) error {
	logrus.Info("Shutting down session manager")
	s.sessionManager.Shutdown()
	return nil
}

// handleMCPConnection handles WebSocket connections for MCP protocol
func (s *MCPServer) handleMCPConnection(w http.ResponseWriter, r *http.Request) {
	// Extract API key from query parameters or headers
	apiKey := r.URL.Query().Get("api_key")
	if apiKey == "" {
		apiKey = r.Header.Get("X-API-Key")
	}

	if apiKey == "" {
		http.Error(w, "API key required", http.StatusUnauthorized)
		return
	}

	// Get or create session
	session, err := s.sessionManager.GetOrCreateSession(apiKey)
	if err != nil {
		logrus.WithError(err).Error("Failed to get session")
		http.Error(w, "Authentication failed", http.StatusUnauthorized)
		return
	}

	// Upgrade to WebSocket
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		logrus.WithError(err).Error("Failed to upgrade to WebSocket")
		return
	}
	defer conn.Close()

	logrus.WithFields(logrus.Fields{
		"user_id":    session.UserID,
		"session_id": session.SessionToken[:8] + "...",
	}).Info("MCP connection established")

	// Handle MCP protocol
	s.handleMCPProtocol(conn, session)
}

// handleMCPProtocol handles the MCP protocol over WebSocket
func (s *MCPServer) handleMCPProtocol(conn *websocket.Conn, session *config.UserSession) {
	for {
		// Read message
		_, messageData, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				logrus.WithError(err).Error("WebSocket error")
			}
			break
		}

		// Parse MCP message
		var mcpMessage MCPMessage
		if err := json.Unmarshal(messageData, &mcpMessage); err != nil {
			logrus.WithError(err).Error("Failed to parse MCP message")
			s.sendError(conn, "invalid_message", "Failed to parse message", nil)
			continue
		}

		// Handle message based on method
		response := s.handleMCPMessage(&mcpMessage, session)

		// Send response
		if err := conn.WriteJSON(response); err != nil {
			logrus.WithError(err).Error("Failed to send response")
			break
		}
	}
}

// handleMCPMessage processes an MCP message and returns a response
func (s *MCPServer) handleMCPMessage(message *MCPMessage, session *config.UserSession) *MCPMessage {
	switch message.Method {
	case "initialize":
		return s.handleInitialize(message, session)
	case "tools/list":
		return s.handleToolsList(message, session)
	case "tools/call":
		return s.handleToolCall(message, session)
	default:
		return s.createErrorResponse(message.ID, "method_not_found", fmt.Sprintf("Unknown method: %s", message.Method), nil)
	}
}

// handleInitialize handles the MCP initialize method
func (s *MCPServer) handleInitialize(message *MCPMessage, session *config.UserSession) *MCPMessage {
	capabilities := map[string]interface{}{
		"tools": map[string]interface{}{
			"listChanged": false,
		},
	}

	serverInfo := map[string]interface{}{
		"name":    "Dynamic MCP Server",
		"version": "1.0.0",
	}

	result := map[string]interface{}{
		"protocolVersion": "2024-11-05",
		"capabilities":    capabilities,
		"serverInfo":      serverInfo,
	}

	return &MCPMessage{
		JSONRPC: "2.0",
		ID:      message.ID,
		Result:  result,
	}
}

// handleToolsList handles the tools/list method
func (s *MCPServer) handleToolsList(message *MCPMessage, session *config.UserSession) *MCPMessage {
	tools := make([]interface{}, 0)

	// Add all configured tools
	for _, toolConfig := range s.config.GetAllTools() {
		tool := map[string]interface{}{
			"name":        toolConfig.Config.Name,
			"description": toolConfig.Config.Description,
			"inputSchema": s.generateInputSchema(&toolConfig.Config),
		}
		tools = append(tools, tool)
	}

	result := map[string]interface{}{
		"tools": tools,
	}

	return &MCPMessage{
		JSONRPC: "2.0",
		ID:      message.ID,
		Result:  result,
	}
}

// handleToolCall handles the tools/call method
func (s *MCPServer) handleToolCall(message *MCPMessage, session *config.UserSession) *MCPMessage {
	// Extract tool call parameters
	params, ok := message.Params.(map[string]interface{})
	if !ok {
		return s.createErrorResponse(message.ID, "invalid_params", "Invalid parameters", nil)
	}

	toolName, ok := params["name"].(string)
	if !ok {
		return s.createErrorResponse(message.ID, "invalid_params", "Tool name is required", nil)
	}

	arguments, _ := params["arguments"].(map[string]interface{})

	// Find tool configuration
	toolConfig, exists := s.config.GetToolByName(toolName)
	if !exists {
		return s.createErrorResponse(message.ID, "tool_not_found", fmt.Sprintf("Tool %s not found", toolName), nil)
	}

	// Execute the tool
	result, err := s.executor.ExecuteTool(context.Background(), &toolConfig.Config, arguments, session)
	if err != nil {
		return s.createErrorResponse(message.ID, "execution_error", err.Error(), nil)
	}

	return &MCPMessage{
		JSONRPC: "2.0",
		ID:      message.ID,
		Result:  result,
	}
}

// generateInputSchema generates JSON schema for tool input
func (s *MCPServer) generateInputSchema(tool *config.ToolDetail) map[string]interface{} {
	schema := map[string]interface{}{
		"type":       "object",
		"properties": make(map[string]interface{}),
		"required":   make([]string, 0),
	}

	properties := schema["properties"].(map[string]interface{})
	required := schema["required"].([]string)

	// Add parameters from both params_schema and body_schema
	for name, param := range tool.ParamsSchema {
		properties[name] = map[string]interface{}{
			"type":        param.Type,
			"description": param.Description,
		}
		if param.Required {
			required = append(required, name)
		}
	}

	for name, param := range tool.BodySchema {
		properties[name] = map[string]interface{}{
			"type":        param.Type,
			"description": param.Description,
		}
		if param.Required {
			required = append(required, name)
		}
	}

	schema["required"] = required
	return schema
}

// createErrorResponse creates an MCP error response
func (s *MCPServer) createErrorResponse(id interface{}, code, message string, data interface{}) *MCPMessage {
	return &MCPMessage{
		JSONRPC: "2.0",
		ID:      id,
		Error: &MCPError{
			Code:    code,
			Message: message,
			Data:    data,
		},
	}
}

// sendError sends an error message over WebSocket
func (s *MCPServer) sendError(conn *websocket.Conn, code, message string, data interface{}) {
	errorMsg := s.createErrorResponse(nil, code, message, data)
	if err := conn.WriteJSON(errorMsg); err != nil {
		logrus.WithError(err).Error("Failed to send error message")
	}
}

// handleHealth handles health check requests
func (s *MCPServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	health := map[string]interface{}{
		"status":           "healthy",
		"active_sessions":  s.sessionManager.GetSessionCount(),
		"available_tools":  len(s.config.GetAllTools()),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

// handleToolsListHTTP handles HTTP requests for tools list
func (s *MCPServer) handleToolsListHTTP(w http.ResponseWriter, r *http.Request) {
	tools := make([]interface{}, 0)

	for _, toolConfig := range s.config.GetAllTools() {
		tool := map[string]interface{}{
			"name":        toolConfig.Config.Name,
			"description": toolConfig.Config.Description,
			"method":      toolConfig.Config.Method,
			"url":         toolConfig.Config.URL,
			"auth_required": toolConfig.Config.AuthRequired,
		}
		tools = append(tools, tool)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"tools": tools,
	})
}