package config

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sirupsen/logrus"
)

// LoadConfig loads configuration from the specified directory
func LoadConfig(configPath string) (*Config, error) {
	// Check if the path is a file or directory
	info, err := os.Stat(configPath)
	if err != nil {
		return nil, fmt.Errorf("config path does not exist: %w", err)
	}

	var config *Config

	if info.IsDir() {
		// Load from directory containing multiple JSON files
		config, err = loadFromDirectory(configPath)
	} else {
		// Load from single JSON file
		config, err = loadFromFile(configPath)
	}

	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// Validate configuration
	if err := validateConfig(config); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	logrus.WithFields(logrus.Fields{
		"auth_tools":    len(config.AuthToolConfigs),
		"example_tools": len(config.Examples),
	}).Info("Configuration loaded successfully")

	return config, nil
}

// loadFromFile loads configuration from a single JSON file
func loadFromFile(filePath string) (*Config, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	return &config, nil
}

// loadFromDirectory loads configuration from multiple JSON files in a directory
func loadFromDirectory(dirPath string) (*Config, error) {
	config := &Config{
		AuthToolConfigs: make([]ToolConfig, 0),
		Examples:        make([]ToolConfig, 0),
	}

	// Walk through the directory
	err := filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// Skip directories and non-JSON files
		if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
			return nil
		}

		// Determine file type based on name or location
		fileName := d.Name()
		
		if fileName == "mcp_tool.json" || fileName == "config.json" {
			// Main configuration file
			mainConfig, err := loadFromFile(path)
			if err != nil {
				return fmt.Errorf("failed to load main config from %s: %w", path, err)
			}
			
			// Merge main config
			config.SessionManagement = mainConfig.SessionManagement
			config.MCPServerConfig = mainConfig.MCPServerConfig
			config.AuthToolConfigs = append(config.AuthToolConfigs, mainConfig.AuthToolConfigs...)
			config.Examples = append(config.Examples, mainConfig.Examples...)
			
			return nil
		}

		// Load individual tool configuration
		toolConfig, err := loadToolConfig(path)
		if err != nil {
			logrus.WithError(err).WithField("file", path).Warn("Failed to load tool config, skipping")
			return nil // Continue processing other files
		}

		// Categorize tool based on filename or content
		if strings.Contains(strings.ToLower(fileName), "auth") {
			config.AuthToolConfigs = append(config.AuthToolConfigs, *toolConfig)
		} else {
			config.Examples = append(config.Examples, *toolConfig)
		}

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to walk directory: %w", err)
	}

	return config, nil
}

// loadToolConfig loads a single tool configuration from a JSON file
func loadToolConfig(filePath string) (*ToolConfig, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Try to parse as ToolConfig first
	var toolConfig ToolConfig
	if err := json.Unmarshal(data, &toolConfig); err == nil && toolConfig.Config.Name != "" {
		toolConfig.Filename = filepath.Base(filePath)
		return &toolConfig, nil
	}

	// Try to parse as ToolDetail directly
	var toolDetail ToolDetail
	if err := json.Unmarshal(data, &toolDetail); err == nil && toolDetail.Name != "" {
		return &ToolConfig{
			Filename: filepath.Base(filePath),
			Config:   toolDetail,
		}, nil
	}

	return nil, fmt.Errorf("invalid tool configuration format")
}

// validateConfig validates the loaded configuration
func validateConfig(config *Config) error {
	if config == nil {
		return fmt.Errorf("config is nil")
	}

	// Validate tool configurations
	allTools := append(config.AuthToolConfigs, config.Examples...)
	toolNames := make(map[string]bool)

	for i, tool := range allTools {
		if tool.Config.Name == "" {
			return fmt.Errorf("tool at index %d has empty name", i)
		}

		if toolNames[tool.Config.Name] {
			return fmt.Errorf("duplicate tool name: %s", tool.Config.Name)
		}
		toolNames[tool.Config.Name] = true

		if tool.Config.Method == "" {
			return fmt.Errorf("tool %s has empty method", tool.Config.Name)
		}

		if tool.Config.URL == "" {
			return fmt.Errorf("tool %s has empty URL", tool.Config.Name)
		}
	}

	return nil
}

// GetToolByName returns a tool configuration by name
func (c *Config) GetToolByName(name string) (*ToolConfig, bool) {
	// Search in auth tools
	for _, tool := range c.AuthToolConfigs {
		if tool.Config.Name == name {
			return &tool, true
		}
	}

	// Search in example tools
	for _, tool := range c.Examples {
		if tool.Config.Name == name {
			return &tool, true
		}
	}

	return nil, false
}

// GetAllTools returns all tool configurations
func (c *Config) GetAllTools() []ToolConfig {
	allTools := make([]ToolConfig, 0, len(c.AuthToolConfigs)+len(c.Examples))
	allTools = append(allTools, c.AuthToolConfigs...)
	allTools = append(allTools, c.Examples...)
	return allTools
}