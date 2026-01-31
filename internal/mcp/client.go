package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	serverURL  string
	serverType string
	httpClient *http.Client
}

// Tool 描述 MCP Server 暴露的工具元信息。
// 这里不依赖 Eino 内置类型，而是按照 MCP Server 返回的 JSON 结构自定义。
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

func NewClient(serverURL, serverType string) *Client {
	return &Client{
		serverURL:  serverURL,
		serverType: serverType,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GetTools 获取MCP Server提供的工具列表
func (c *Client) GetTools(ctx context.Context) ([]Tool, error) {
	switch c.serverType {
	case "sse", "http":
		return c.getToolsHTTP(ctx)
	case "stdio":
		return c.getToolsStdio(ctx)
	default:
		return nil, fmt.Errorf("unsupported MCP server type: %s", c.serverType)
	}
}

// CallTool 调用MCP工具
func (c *Client) CallTool(ctx context.Context, toolName string, arguments map[string]interface{}) (interface{}, error) {
	switch c.serverType {
	case "sse", "http":
		return c.callToolHTTP(ctx, toolName, arguments)
	case "stdio":
		return c.callToolStdio(ctx, toolName, arguments)
	default:
		return nil, fmt.Errorf("unsupported MCP server type: %s", c.serverType)
	}
}

// getToolsHTTP 通过HTTP获取工具列表
func (c *Client) getToolsHTTP(ctx context.Context) ([]Tool, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.serverURL+"/tools/list", nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	return result.Tools, nil
}

// callToolHTTP 通过HTTP调用工具
// 如果 serverType 是 "sse"，会尝试使用 SSE 流式调用
func (c *Client) callToolHTTP(ctx context.Context, toolName string, arguments map[string]interface{}) (interface{}, error) {
	// 如果配置为 SSE 模式，尝试使用 SSE 流式调用
	if c.serverType == "sse" {
		return c.callToolSSE(ctx, toolName, arguments)
	}

	// 否则使用普通 HTTP 调用
	return c.callToolHTTPPlain(ctx, toolName, arguments)
}

// callToolHTTPPlain 普通 HTTP JSON 调用工具
func (c *Client) callToolHTTPPlain(ctx context.Context, toolName string, arguments map[string]interface{}) (interface{}, error) {
	payload := map[string]interface{}{
		"name":      toolName,
		"arguments": arguments,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.serverURL+"/tools/call",
		io.NopCloser(bytes.NewReader(jsonData)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result struct {
		Content interface{} `json:"content"`
		Error   string      `json:"error,omitempty"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	if result.Error != "" {
		return nil, fmt.Errorf("tool error: %s", result.Error)
	}

	return result.Content, nil
}

// callToolSSE 通过 SSE 流式调用工具
func (c *Client) callToolSSE(ctx context.Context, toolName string, arguments map[string]interface{}) (interface{}, error) {
	payload := map[string]interface{}{
		"name":      toolName,
		"arguments": arguments,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.serverURL+"/tools/call",
		io.NopCloser(bytes.NewReader(jsonData)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// 检查响应类型
	contentType := resp.Header.Get("Content-Type")
	if contentType != "text/event-stream" {
		// 如果不是 SSE，回退到普通 HTTP 解析
		return c.callToolHTTPPlain(ctx, toolName, arguments)
	}

	// 解析 SSE 流
	scanner := bufio.NewScanner(resp.Body)
	var result interface{}
	var resultError error

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		// 解析 SSE 格式：event: <event_type>\ndata: <json_data>
		if strings.HasPrefix(line, "event: ") {
			eventType := strings.TrimPrefix(line, "event: ")
			if !scanner.Scan() {
				break
			}
			dataLine := scanner.Text()
			if !strings.HasPrefix(dataLine, "data: ") {
				continue
			}

			dataJSON := strings.TrimPrefix(dataLine, "data: ")

			switch eventType {
			case "result":
				// 解析结果
				var resultData struct {
					Content interface{} `json:"content"`
				}
				if err := json.Unmarshal([]byte(dataJSON), &resultData); err == nil {
					result = resultData.Content
				}
			case "error":
				// 解析错误
				var errorData struct {
					Error string `json:"error"`
				}
				if err := json.Unmarshal([]byte(dataJSON), &errorData); err == nil {
					resultError = fmt.Errorf("tool error: %s", errorData.Error)
				}
			case "done":
				// 完成，退出循环
				break
			case "start", "progress":
				// 忽略开始和进度事件，继续读取
				continue
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("SSE stream error: %w", err)
	}

	if resultError != nil {
		return nil, resultError
	}

	if result == nil {
		return nil, fmt.Errorf("no result received from SSE stream")
	}

	return result, nil
}

// getToolsStdio 通过Stdio获取工具列表（需要实现进程通信）
func (c *Client) getToolsStdio(ctx context.Context) ([]Tool, error) {
	// TODO: 实现stdio通信
	return nil, fmt.Errorf("stdio transport not yet implemented")
}

// callToolStdio 通过Stdio调用工具
func (c *Client) callToolStdio(ctx context.Context, toolName string, arguments map[string]interface{}) (interface{}, error) {
	// TODO: 实现stdio通信
	return nil, fmt.Errorf("stdio transport not yet implemented")
}
