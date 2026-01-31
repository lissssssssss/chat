package config

import (
	"os"
)

type Config struct {
	Port              string
	DeepSeekAPIKey    string
	DeepSeekBaseURL   string
	DeepSeekModel     string
	MCPServerURL      string
	MCPServerType     string // sse, stdio, http
	EnableThinking    bool
}

func Load() *Config {
	return &Config{
		Port:              getEnv("PORT", "8080"),
		DeepSeekAPIKey:    getEnv("DEEPSEEK_API_KEY", ""),
		DeepSeekBaseURL:   getEnv("DEEPSEEK_BASE_URL", "https://api.deepseek.com"),
		DeepSeekModel:     getEnv("DEEPSEEK_MODEL", "deepseek-chat"),
		MCPServerURL:      getEnv("MCP_SERVER_URL", ""),
		MCPServerType:     getEnv("MCP_SERVER_TYPE", "sse"),
		EnableThinking:    getEnv("ENABLE_THINKING", "true") == "true",
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

