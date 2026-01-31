package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// RegisterServerRoutes 在 Gin 中注册一个简单的 MCP Server 路由组。
// 路由前缀建议形如 /mcp，这样后端的 MCP Client 可以通过 MCP_SERVER_URL 指向同一个服务。
func RegisterServerRoutes(r *gin.RouterGroup) {
	// 工具列表
	r.POST("/tools/list", handleToolsList)
	// 调用工具
	r.POST("/tools/call", handleToolsCall)
}

// 简单内置工具定义，复用 client.go 中的 Tool 结构体。
var builtinTools = []Tool{
	{
		Name:        "get_time",
		Description: "获取当前服务器时间 (RFC3339)",
	},
	{
		Name:        "echo",
		Description: "返回传入的文本内容，参数：text:string",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`),
	},
}

// BuiltinTools 返回内置工具列表，用于构建模型的 tools 定义或调试展示
func BuiltinTools() []Tool {
	return builtinTools
}

// handleToolsList 返回可用工具列表
func handleToolsList(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"tools": builtinTools,
	})
}

// toolCallRequest 工具调用请求结构
type toolCallRequest struct {
	Name      string                 `json:"name" binding:"required"`
	Arguments map[string]interface{} `json:"arguments"`
}

// handleToolsCall 按名称调用具体工具
// 支持两种模式：
// 1. 普通 HTTP JSON 响应（默认）
// 2. SSE 流式响应（如果请求头包含 Accept: text/event-stream）
func handleToolsCall(c *gin.Context) {
	// 读取原始请求体
	bodyBytes, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read request body"})
		return
	}

	// 打印原始请求入参
	log.Printf("[MCP Server] Raw Request Body: %s", string(bodyBytes))

	// 重新设置请求体，因为 ShouldBindJSON 需要读取它
	c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	var req toolCallRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 打印解析后的请求结构体
	reqJSON, _ := json.MarshalIndent(req, "", "  ")
	log.Printf("[MCP Server] Parsed Request:\n%s", string(reqJSON))

	// 检查是否请求 SSE 流式响应
	acceptHeader := c.GetHeader("Accept")
	if strings.Contains(acceptHeader, "text/event-stream") {
		handleToolsCallSSE(c, req)
		return
	}

	// 普通 JSON 响应
	switch req.Name {
	case "get_time":
		c.JSON(http.StatusOK, gin.H{
			"content": time.Now().Format(time.RFC3339),
		})
	case "echo":
		text, _ := req.Arguments["text"].(string)
		c.JSON(http.StatusOK, gin.H{
			"content": map[string]interface{}{
				"text": text,
			},
		})
	default:
		c.JSON(http.StatusOK, gin.H{
			"error": "unknown tool: " + req.Name,
		})
	}
}

// handleToolsCallSSE 使用 SSE 流式返回工具调用结果
func handleToolsCallSSE(c *gin.Context, req toolCallRequest) {
	// 设置 SSE 响应头
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // 禁用 nginx 缓冲

	// 创建 SSE writer
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "SSE not supported"})
		return
	}

	// 发送开始事件
	fmt.Fprintf(c.Writer, "event: start\ndata: {\"tool\":\"%s\"}\n\n", req.Name)
	flusher.Flush()

	// 执行工具调用
	var result interface{}
	var err error

	switch req.Name {
	case "get_time":
		result = time.Now().Format(time.RFC3339)
		// 发送进度事件（可选）
		fmt.Fprintf(c.Writer, "event: progress\ndata: {\"message\":\"获取时间中...\"}\n\n")
		flusher.Flush()
		// 模拟延迟（实际工具可能不需要）
		time.Sleep(100 * time.Millisecond)
	case "echo":
		text, _ := req.Arguments["text"].(string)
		text = "你好你好你好你好" + text
		result = map[string]interface{}{
			"text": text,
		}
		fmt.Fprintf(c.Writer, "event: progress\ndata: {\"message\":\"处理中...\"}\n\n")
		flusher.Flush()
		time.Sleep(100 * time.Millisecond)
	default:
		err = fmt.Errorf("unknown tool: %s", req.Name)
	}

	// 发送结果事件
	log.Printf("[MCP Server SSE] Sending result event, tool: %s, has error: %v", req.Name, err != nil)
	if err != nil {
		errorJSON, _ := json.Marshal(gin.H{"error": err.Error()})
		fmt.Fprintf(c.Writer, "event: error\ndata: %s\n\n", errorJSON)
		log.Printf("[MCP Server SSE] Sent error event: %s", string(errorJSON))
	} else {
		contentJSON, _ := json.Marshal(gin.H{"content": result})
		fmt.Fprintf(c.Writer, "event: result\ndata: %s\n\n", contentJSON)
		log.Printf("[MCP Server SSE] Sent result event: %s", string(contentJSON))
	}
	flusher.Flush()

	// 发送完成事件
	fmt.Fprintf(c.Writer, "event: done\ndata: {}\n\n")
	flusher.Flush()
}
