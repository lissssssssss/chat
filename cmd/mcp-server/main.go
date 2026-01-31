package main

import (
	"log"
	"os"

	"chat/internal/mcp"

	"github.com/gin-gonic/gin"
)

func main() {
	// MCP Server 端口（默认 3000，可通过环境变量 MCP_SERVER_PORT 配置）
	mcpPort := getEnv("MCP_SERVER_PORT", "3000")

	// 设置Gin路由
	r := gin.Default()

	// 添加CORS中间件
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})

	// MCP Server 路由
	mcpGroup := r.Group("/")
	{
		mcp.RegisterServerRoutes(mcpGroup)
	}

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"service": "mcp-server",
		})
	})

	// 启动 MCP Server
	log.Printf("MCP Server starting on :%s", mcpPort)
	log.Printf("MCP Server URL: http://localhost:%s", mcpPort)
	if err := r.Run(":" + mcpPort); err != nil {
		log.Fatalf("Failed to start MCP Server: %v", err)
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
