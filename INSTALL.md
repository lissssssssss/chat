# 安装指南

## 前置要求

- Go 1.21 或更高版本
- DeepSeek API Key（从 https://platform.deepseek.com 获取）

## 安装步骤

### 1. 安装依赖

```bash
# 安装Gin框架
go get github.com/gin-gonic/gin

# 安装Eino框架
go get github.com/cloudwego/eino

# 整理依赖
go mod tidy
```

**注意**: 如果Eino框架的导入路径不同，请参考 [Eino官方文档](https://github.com/cloudwego/eino) 获取正确的导入路径。

### 2. 配置环境变量

复制 `.env.example` 并配置：

```bash
cp .env.example .env
```

编辑 `.env` 文件，填入你的DeepSeek API Key：

```bash
DEEPSEEK_API_KEY=your_actual_api_key_here
```

### 3. 运行服务

```bash
# 方式1: 直接运行
go run main.go

# 方式2: 使用Makefile
make run

# 方式3: 构建后运行
make build
./bin/chat
```

### 4. 测试接口

```bash
# 健康检查
curl http://localhost:8080/api/v1/health

# 测试对话接口
curl -X POST http://localhost:8080/api/v1/chat/stream \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "你好"}
    ]
  }' \
  --no-buffer
```

## 常见问题

### Q: go mod tidy 失败，找不到Eino包？

A: Eino框架可能还在开发中，导入路径可能不同。请：
1. 访问 https://github.com/cloudwego/eino 查看最新文档
2. 检查正确的导入路径
3. 如果使用替代方案，可能需要调整代码中的导入路径

### Q: DeepSeek API调用失败？

A: 请检查：
1. API Key是否正确
2. 网络连接是否正常
3. DeepSeek服务是否可用

### Q: MCP Server连接失败？

A: 请检查：
1. MCP Server是否正在运行
2. MCP_SERVER_URL配置是否正确
3. MCP Server是否实现了正确的接口

## 开发模式

如果需要在开发模式下运行，可以设置：

```bash
export GIN_MODE=debug
go run main.go
```

