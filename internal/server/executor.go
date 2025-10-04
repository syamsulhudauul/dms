package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/syamsulhudauul/dms/internal/auth"
	"github.com/syamsulhudauul/dms/internal/config"
)

// APIExecutor handles execution of API calls for tools
type APIExecutor struct {
	sessionManager *auth.SessionManager
	httpClient     *http.Client
}

// NewAPIExecutor creates a new API executor
func NewAPIExecutor(sessionManager *auth.SessionManager) *APIExecutor {
	return &APIExecutor{
		sessionManager: sessionManager,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// ExecuteTool executes a tool with the given arguments
func (e *APIExecutor) ExecuteTool(ctx context.Context, tool *config.ToolDetail, arguments map[string]interface{}, session *config.UserSession) (interface{}, error) {
	// Build the request
	req, err := e.buildRequest(ctx, tool, arguments, session)
	if err != nil {
		return nil, fmt.Errorf("failed to build request: %w", err)
	}

	// Set timeout from tool config
	if tool.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(tool.Timeout)*time.Second)
		defer cancel()
		req = req.WithContext(ctx)
	}

	// Execute the request
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Parse response
	return e.parseResponse(resp, body, tool)
}

// buildRequest builds an HTTP request from tool configuration and arguments
func (e *APIExecutor) buildRequest(ctx context.Context, tool *config.ToolDetail, arguments map[string]interface{}, session *config.UserSession) (*http.Request, error) {
	// Build URL with path parameters
	requestURL := tool.URL
	queryParams := url.Values{}
	bodyData := make(map[string]interface{})

	// Separate parameters into URL params and body data
	for key, value := range arguments {
		if e.isPathParam(tool, key) {
			// Replace path parameter in URL
			requestURL = strings.ReplaceAll(requestURL, "{"+key+"}", fmt.Sprintf("%v", value))
		} else if e.isQueryParam(tool, key) {
			// Add to query parameters
			queryParams.Add(key, fmt.Sprintf("%v", value))
		} else {
			// Add to body data
			bodyData[key] = value
		}
	}

	// Add query parameters to URL
	if len(queryParams) > 0 {
		if strings.Contains(requestURL, "?") {
			requestURL += "&" + queryParams.Encode()
		} else {
			requestURL += "?" + queryParams.Encode()
		}
	}

	// Create request body
	var requestBody io.Reader
	if len(bodyData) > 0 && (tool.Method == "POST" || tool.Method == "PUT" || tool.Method == "PATCH") {
		jsonData, err := json.Marshal(bodyData)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal body data: %w", err)
		}
		requestBody = bytes.NewBuffer(jsonData)
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, tool.Method, requestURL, requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	for key, value := range tool.Headers {
		req.Header.Set(key, value)
	}

	// Set content type for body requests
	if requestBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	// Add authentication if required
	if tool.AuthRequired {
		if err := e.addAuthentication(req, tool, session); err != nil {
			return nil, fmt.Errorf("failed to add authentication: %w", err)
		}
	}

	return req, nil
}

// isPathParam checks if a parameter should be used as a path parameter
func (e *APIExecutor) isPathParam(tool *config.ToolDetail, paramName string) bool {
	return strings.Contains(tool.URL, "{"+paramName+"}")
}

// isQueryParam checks if a parameter should be used as a query parameter
func (e *APIExecutor) isQueryParam(tool *config.ToolDetail, paramName string) bool {
	// Check if it's defined in params_schema (typically for GET requests)
	if param, exists := tool.ParamsSchema[paramName]; exists {
		return exists && tool.Method == "GET" || param.Type == "string" || param.Type == "integer" || param.Type == "boolean"
	}
	return tool.Method == "GET"
}

// addAuthentication adds authentication to the request
func (e *APIExecutor) addAuthentication(req *http.Request, tool *config.ToolDetail, session *config.UserSession) error {
	switch tool.AuthType {
	case "session_token", "bearer", "":
		// Use session token as Bearer token
		req.Header.Set("Authorization", "Bearer "+session.SessionToken)
	case "api_key":
		// Use API key
		req.Header.Set("X-API-Key", session.APIKey)
	default:
		return fmt.Errorf("unsupported auth type: %s", tool.AuthType)
	}
	return nil
}

// parseResponse parses the HTTP response and returns structured data
func (e *APIExecutor) parseResponse(resp *http.Response, body []byte, tool *config.ToolDetail) (interface{}, error) {
	// Create response structure
	apiResponse := APIResponse{
		StatusCode: resp.StatusCode,
		Headers:    make(map[string]string),
	}

	// Copy response headers
	for key, values := range resp.Header {
		if len(values) > 0 {
			apiResponse.Headers[key] = values[0]
		}
	}

	// Parse response body
	if len(body) > 0 {
		// Try to parse as JSON
		var jsonBody map[string]interface{}
		if err := json.Unmarshal(body, &jsonBody); err == nil {
			apiResponse.Body = jsonBody
		} else {
			// If not JSON, store as text
			apiResponse.Body = map[string]interface{}{
				"text": string(body),
			}
		}
	}

	// Check for HTTP errors
	if resp.StatusCode >= 400 {
		apiResponse.Error = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, resp.Status)
		
		// Log the error
		logrus.WithFields(logrus.Fields{
			"tool":        tool.Name,
			"status_code": resp.StatusCode,
			"url":         tool.URL,
		}).Warn("Tool execution returned error status")
	}

	// Create MCP tool response
	content := []ContentBlock{}

	if apiResponse.Error != "" {
		// Error response
		content = append(content, ContentBlock{
			Type: "text",
			Text: fmt.Sprintf("Error executing %s: %s", tool.Name, apiResponse.Error),
		})
		
		if apiResponse.Body != nil {
			if bodyJSON, err := json.MarshalIndent(apiResponse.Body, "", "  "); err == nil {
				content = append(content, ContentBlock{
					Type: "text",
					Text: fmt.Sprintf("Response body:\n%s", string(bodyJSON)),
				})
			}
		}
		
		return ToolCallResponse{
			Content: content,
			IsError: true,
		}, nil
	}

	// Success response
	if apiResponse.Body != nil {
		if bodyJSON, err := json.MarshalIndent(apiResponse.Body, "", "  "); err == nil {
			content = append(content, ContentBlock{
				Type: "text",
				Text: fmt.Sprintf("Successfully executed %s:\n%s", tool.Name, string(bodyJSON)),
			})
		} else {
			content = append(content, ContentBlock{
				Type: "text",
				Text: fmt.Sprintf("Successfully executed %s", tool.Name),
			})
		}
	} else {
		content = append(content, ContentBlock{
			Type: "text",
			Text: fmt.Sprintf("Successfully executed %s (no response body)", tool.Name),
		})
	}

	return ToolCallResponse{
		Content: content,
		IsError: false,
	}, nil
}