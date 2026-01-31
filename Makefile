.PHONY: run build test tidy clean run-mcp build-mcp

# 运行主服务
run:
	go run main.go

# 运行 MCP Server（独立端口）
run-mcp:
	go run cmd/mcp-server/main.go

# 构建主服务
build:
	go build -o bin/chat main.go

# 构建 MCP Server
build-mcp:
	go build -o bin/mcp-server cmd/mcp-server/main.go

# 测试
test:
	go test ./...

# 整理依赖
tidy:
	go mod tidy

# 清理
clean:
	rm -rf bin/
	go clean

# 运行示例客户端
example:
	go run examples/client.go "你好"

