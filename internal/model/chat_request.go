package model

type Message struct {
	Role    string `json:"role" binding:"required"`    // user, assistant, system
	Content string `json:"content" binding:"required"`
}

type ChatRequest struct {
	Messages     []Message `json:"messages" binding:"required"`
	MCPServerURL string    `json:"mcp_server_url,omitempty"` // 可选：动态指定MCP Server
	Temperature  float64   `json:"temperature,omitempty"`
	MaxTokens    int       `json:"max_tokens,omitempty"`
}

