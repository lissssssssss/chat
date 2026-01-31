# AI对话助手接口

基于 Golang + Eino框架 + DeepSeek V3.2 + Gin框架 实现的AI对话助手接口，支持SSE流式响应、MCP工具调用和思考过程展示。

## 功能特性

- ✅ **SSE流式接口**：实时流式返回AI响应
- ✅ **DeepSeek V3.2集成**：使用DeepSeek大模型进行对话
- ✅ **MCP工具支持**：可指定MCP Server并调用其提供的工具
- ✅ **工具调用追踪**：实时返回大模型调用MCP工具的过程和结果
- ✅ **思考过程展示**：支持返回大模型的思考过程（reasoning）

## 技术栈

- **语言**: Go 1.24+
- **Web框架**: Gin
- **AI框架**: Eino (字节开源)
- **大模型**: DeepSeek V3.2
- **协议**: MCP (Model Context Protocol)

## 快速开始

### 1. 安装依赖

```bash
go mod tidy
```

**注意**: 如果Eino框架的依赖无法自动解析，请手动添加：

```bash
go get github.com/cloudwego/eino
go get github.com/gin-gonic/gin
```

### 2. 配置环境变量

创建 `.env` 文件或设置环境变量：

```bash
# 服务端口
export PORT=8080

# DeepSeek API配置
export DEEPSEEK_API_KEY=your_api_key_here
export DEEPSEEK_BASE_URL=https://api.deepseek.com/beta
export DEEPSEEK_MODEL=deepseek-chat

# MCP Server配置（可选）
export MCP_SERVER_URL=http://localhost:3000
export MCP_SERVER_TYPE=sse  # sse, http, stdio

# 是否启用思考过程
export ENABLE_THINKING=true
```

### 3. 启动服务

**启动主服务（AI对话接口）：**

```bash
# 方式1: 直接运行
go run main.go

# 方式2: 使用Makefile
make run

# 方式3: 构建后运行
make build
./bin/chat
```

主服务将在 `http://localhost:8080` 启动。

**启动 MCP Server（独立端口，可选）：**

```bash
# 方式1: 直接运行
go run cmd/mcp-server/main.go

# 方式2: 使用Makefile
make run-mcp

# 方式3: 构建后运行
make build-mcp
./bin/mcp-server
```

MCP Server 默认在 `http://localhost:3000` 启动（可通过 `MCP_SERVER_PORT` 环境变量配置）。

**注意：** 如果使用独立的 MCP Server，需要在请求时指定 `mcp_server_url` 为 `http://localhost:3000`，或在环境变量中配置 `MCP_SERVER_URL=http://localhost:3000`。

## API接口

### 流式对话接口

**POST** `/api/v1/chat/stream`

**请求体**:
```json
{
  "messages": [
    {
      "role": "user",
      "content": "你好，请帮我查询天气"
    }
  ],
  "mcp_server_url": "http://localhost:3000",  // 可选：动态指定MCP Server
  "temperature": 0.7,  // 可选
  "max_tokens": 2000   // 可选
}
```

**响应格式** (SSE流式):

```
data: {"type":"thinking","content":"用户想要查询天气，我需要调用天气查询工具..."}

data: {"type":"tool_call","content":{"id":"call_123","name":"get_weather","arguments":{"city":"北京"}}}

data: {"type":"tool_result","content":{"tool_name":"get_weather","result":{"temperature":25,"condition":"晴天"}}}

data: {"type":"message","content":"根据"}

data: {"type":"message","content":"查询"}

data: {"type":"message","content":"结果"}

data: {"type":"message","content":"，北京今天的天气是晴天，温度25度。"}

data: [DONE]
```

**注意**: `message` 类型的事件是流式增量更新的，每个事件只包含新增的内容片段。

**事件类型说明**:
- `message`: AI返回的消息内容（流式增量更新）
- `thinking`: 大模型的思考过程（如果启用）
- `tool_call`: 工具调用请求
- `tool_result`: 工具调用结果

**注意**: 如果发生错误，接口会直接返回 HTTP 500 状态码。

### 健康检查

**GET** `/api/v1/health`

返回服务状态。

## 使用示例

### JavaScript客户端示例

```javascript
const response = await fetch('http://localhost:8080/api/v1/chat/stream', {
  method: 'POST',
  headers: {
    'Content-Type': 'application/json',
  },
  body: JSON.stringify({
    messages: [
      { role: 'user', content: '你好' }
    ]
  })
});

const reader = response.body.getReader();
const decoder = new TextDecoder();

while (true) {
  const { done, value } = await reader.read();
  if (done) break;
  
  const chunk = decoder.decode(value);
  const lines = chunk.split('\n');
  
  for (const line of lines) {
    if (line.startsWith('data: ')) {
      const data = line.slice(6);
      if (data === '[DONE]') {
        console.log('Stream completed');
        break;
      }
      
      try {
        const event = JSON.parse(data);
        switch (event.type) {
          case 'message':
            // 流式消息需要累积
            process.stdout.write(event.content);
            break;
          case 'thinking':
            console.log('\n[思考]', event.content);
            break;
          case 'tool_call':
            console.log('\n[工具调用]', event.content.name, event.content.arguments);
            break;
          case 'tool_result':
            console.log('\n[工具结果]', event.content);
            break;
        }
      } catch (e) {
        console.error('Parse error:', e);
      }
    }
  }
}
```

### Go客户端示例

```bash
go run examples/client.go "你好"
```

### cURL示例

```bash
curl -X POST http://localhost:8080/api/v1/chat/stream \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "你好"}
    ]
  }' \
  --no-buffer
```

## MCP Server集成

### 支持的传输方式

- **SSE** (Server-Sent Events): 通过HTTP SSE连接
- **HTTP**: 标准HTTP请求/响应
- **Stdio**: 标准输入输出（待实现）

### MCP Server接口要求

MCP Server需要提供以下接口：

1. **获取工具列表**: `POST /tools/list`
   ```json
   {
     "tools": [
       {
         "name": "get_weather",
         "description": "获取天气信息",
         "parameters": {...}
       }
     ]
   }
   ```

2. **调用工具**: `POST /tools/call`
   ```json
   {
     "name": "get_weather",
     "arguments": {"city": "北京"}
   }
   ```

## 项目结构

```
chat/
├── main.go                 # 入口文件
├── go.mod                  # 依赖管理
├── Makefile               # 构建脚本
├── README.md              # 文档
├── .env.example           # 环境变量示例
├── examples/              # 示例代码
│   └── client.go         # 客户端示例
└── internal/
    ├── config/           # 配置管理
    │   └── config.go
    ├── handler/          # HTTP处理器
    │   └── chat_handler.go
    ├── service/          # 业务逻辑
    │   └── chat_service.go
    ├── model/            # 数据模型
    │   └── chat_request.go
    └── mcp/              # MCP客户端
        └── client.go
```

## 开发说明

### 依赖包

主要依赖：
- `github.com/cloudwego/eino`: Eino AI框架
- `github.com/gin-gonic/gin`: Gin Web框架

### 扩展开发

1. **添加新的MCP传输方式**: 在 `internal/mcp/client.go` 中实现对应方法
2. **自定义回调处理**: 在 `internal/service/chat_service.go` 中添加回调逻辑
3. **添加中间件**: 在 `main.go` 中添加Gin中间件

## 注意事项

1. DeepSeek API Key需要从 [DeepSeek官网](https://platform.deepseek.com) 获取
2. MCP Server需要按照MCP协议实现相应接口，默认地址为 `http://localhost:3000`
3. SSE流式响应需要客户端支持EventSource或手动解析SSE格式
4. 思考过程功能需要DeepSeek V3.2模型支持，默认启用
5. 前端界面支持 Enter 键发送消息，Shift+Enter 换行
6. 首次运行前请执行 `go mod tidy` 安装依赖
7. 如果发生错误，接口会返回 HTTP 500 状态码，不会通过 SSE 事件传递错误信息

## 许可证

MIT License

