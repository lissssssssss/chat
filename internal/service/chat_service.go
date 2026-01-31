package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"

	"chat/internal/config"
	"chat/internal/mcp"
	chatmodel "chat/internal/model"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	jsonschema "github.com/eino-contrib/jsonschema"
)

// ChatService 使用 Eino ADK ChatModelAgent 调用 DeepSeek，并将结果转成统一的流事件。
type ChatService struct {
	cfg       *config.Config
	llm       *deepseek.ChatModel
	mcpClient *mcp.Client
}

// StreamEvent 是对前端暴露的统一事件模型，使用不同的 type 区分不同类型。
type StreamEvent struct {
	Type    string      `json:"type"`    // message, thinking, tool_call, tool_result, error, tool_list
	Content interface{} `json:"content"` // 根据 type 不同，content 结构不同
}

func NewChatService(cfg *config.Config) *ChatService {
	var mcpClient *mcp.Client
	if cfg.MCPServerURL != "" {
		mcpClient = mcp.NewClient(cfg.MCPServerURL, cfg.MCPServerType)
	}

	llm, err := deepseek.NewChatModel(context.Background(), &deepseek.ChatModelConfig{
		APIKey:  cfg.DeepSeekAPIKey,
		BaseURL: cfg.DeepSeekBaseURL,
		Model:   cfg.DeepSeekModel,
	})
	if err != nil {
		panic(fmt.Sprintf("failed to init DeepSeek ChatModel: %v", err))
	}

	return &ChatService{
		cfg:       cfg,
		llm:       llm,
		mcpClient: mcpClient,
	}
}

// StreamChat 使用 Eino ADK ChatModelAgent 实现流式对话接口，区分不同类型的事件。
func (s *ChatService) StreamChat(ctx context.Context, req *chatmodel.ChatRequest) (<-chan *StreamEvent, <-chan error) {
	eventChan := make(chan *StreamEvent, 100)
	errChan := make(chan error, 1)

	go func() {
		defer close(eventChan)
		defer close(errChan)

		// 转换用户消息
		messages := s.convertMessages(req.Messages)

		// 确定使用哪个 MCP 客户端
		var activeMCPClient *mcp.Client
		if req.MCPServerURL != "" {
			activeMCPClient = mcp.NewClient(req.MCPServerURL, s.cfg.MCPServerType)
		} else if s.mcpClient != nil {
			activeMCPClient = s.mcpClient
		}

		// 获取工具列表
		var tools []tool.BaseTool
		var toolCallIDMap map[string]string // 存储 tool_name -> tool_call_id 的映射（用于在 InvokableRun 中查找）
		if activeMCPClient != nil {
			mcpTools, err := activeMCPClient.GetTools(ctx)
			if err == nil && len(mcpTools) > 0 {
				tools, toolCallIDMap = s.convertMCPToolsToEinoTools(ctx, mcpTools, activeMCPClient, eventChan)
			}
		}

		// 创建 ADK ChatModelAgent
		agent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
			Name:        "chat_agent",
			Description: "AI chat assistant with tool calling support",
			Model:       s.llm,
			ToolsConfig: adk.ToolsConfig{
				ToolsNodeConfig: compose.ToolsNodeConfig{
					Tools: tools,
				},
			},
		})
		if err != nil {
			errChan <- fmt.Errorf("failed to create agent: %w", err)
			return
		}

		// 运行 agent
		iter := agent.Run(ctx, &adk.AgentInput{
			Messages:        messages,
			EnableStreaming: true,
		})

		// 处理流式事件
		for {
			event, ok := iter.Next()
			if !ok {
				return
			}

			// 打印原始 AgentEvent
			eventJSON, _ := json.MarshalIndent(event, "", "  ")
			log.Printf("[RAW EVENT] AgentEvent:\n%s\n", string(eventJSON))

			if event.Err != nil {
				errChan <- fmt.Errorf("agent error: %w", event.Err)
				return
			}

			// 检查是否有消息输出
			if event.Output == nil || event.Output.MessageOutput == nil {
				continue
			}

			mv := event.Output.MessageOutput

			// 如果是流式的，使用 MessageStream 读取流式内容
			if mv.IsStreaming && mv.MessageStream != nil {
				// 打印流式 MessageVariant 信息
				log.Printf("[RAW EVENT] MessageVariant (streaming): IsStreaming=%v, Role=%v, ToolName=%v\n", mv.IsStreaming, mv.Role, mv.ToolName)

				stream := mv.MessageStream
				defer stream.Close()

				// 跟踪当前状态
				var hasThinking, hasMessage bool

				for {
					msg, err := stream.Recv()
					if err == io.EOF {
						// 流结束时，发送所有 end 事件
						if hasThinking {
							eventChan <- &StreamEvent{Type: "thinking_end", Content: ""}
						}
						if hasMessage {
							eventChan <- &StreamEvent{Type: "message_end", Content: ""}
						}
						break
					}
					if err != nil {
						errChan <- fmt.Errorf("stream recv error: %w", err)
						return
					}

					// 打印流式消息数据
					msgJSON, _ := json.MarshalIndent(msg, "", "  ")
					log.Printf("[RAW EVENT] Message from stream:\n%s\n", string(msgJSON))

					// 提取思考过程
					hasReasoning := false
					if s.cfg.EnableThinking {
						if reasoning, ok := deepseek.GetReasoningContent(msg); ok && reasoning != "" {
							hasReasoning = true
							if !hasThinking {
								// 思考开始
								eventChan <- &StreamEvent{Type: "thinking_start", Content: ""}
								hasThinking = true
							}
							eventChan <- &StreamEvent{
								Type:    "thinking",
								Content: reasoning,
							}
						}
					}
					// 如果之前有思考但现在没有了，发送结束事件
					if hasThinking && !hasReasoning {
						eventChan <- &StreamEvent{Type: "thinking_end", Content: ""}
						hasThinking = false
					}

					// 处理工具调用
					// 注意：tool_call 和 tool_result 事件现在在 mcpToolWrapper.InvokableRun 中处理
					// 这里只需要更新 toolCallIDMap，以便 InvokableRun 可以查找 tool_call_id
					if len(msg.ToolCalls) > 0 {
						for _, tc := range msg.ToolCalls {
							if tc.Function.Name != "" && toolCallIDMap != nil {
								toolCallIDMap[tc.Function.Name] = tc.ID
							}
						}
					}

					// 处理消息内容（流式增量）
					hasContent := msg.Content != ""
					if hasContent {
						if !hasMessage {
							// 消息开始
							eventChan <- &StreamEvent{Type: "message_start", Content: ""}
							hasMessage = true
						}
						eventChan <- &StreamEvent{
							Type:    "message",
							Content: msg.Content,
						}
					}
					// 如果之前有消息但现在没有了，发送结束事件
					if hasMessage && !hasContent {
						eventChan <- &StreamEvent{Type: "message_end", Content: ""}
						hasMessage = false
					}
				}
			} else {
				// 非流式，获取完整消息
				msg, err := mv.GetMessage()
				if err != nil {
					continue
				}

				// 处理 tool 角色的消息（工具执行结果）
				// 注意：tool_result 事件现在在 mcpToolWrapper.InvokableRun 中处理，这里跳过
				if mv.Role == schema.Tool {
					continue
				}

				// 提取思考过程
				if s.cfg.EnableThinking {
					if reasoning, ok := deepseek.GetReasoningContent(msg); ok && reasoning != "" {
						eventChan <- &StreamEvent{
							Type:    "thinking",
							Content: reasoning,
						}
					}
				}

				// 处理工具调用
				// 注意：tool_call 事件现在在 mcpToolWrapper.InvokableRun 中处理
				// 这里只需要更新 toolCallIDMap，以便 InvokableRun 可以查找 tool_call_id
				if len(msg.ToolCalls) > 0 {
					for _, tc := range msg.ToolCalls {
						if tc.Function.Name != "" && toolCallIDMap != nil {
							toolCallIDMap[tc.Function.Name] = tc.ID
						}
					}
				}

				// 处理消息内容
				if msg.Content != "" {
					eventChan <- &StreamEvent{
						Type:    "message",
						Content: msg.Content,
					}
				}
			}
		}
	}()

	return eventChan, errChan
}

// convertMessages 将业务侧的 Message 转为 Eino 的 schema.Message
func (s *ChatService) convertMessages(msgs []chatmodel.Message) []*schema.Message {
	out := make([]*schema.Message, 0, len(msgs))
	for _, m := range msgs {
		role := schema.User
		switch m.Role {
		case "system":
			role = schema.System
		case "assistant":
			role = schema.Assistant
		case "tool":
			role = schema.Tool
		}
		out = append(out, &schema.Message{
			Role:    role,
			Content: m.Content,
		})
	}
	return out
}

// mcpToolWrapper 实现 tool.InvokableTool 接口，包装 MCP 工具
type mcpToolWrapper struct {
	mcpTool       mcp.Tool
	mcpClient     *mcp.Client
	eventChan     chan<- *StreamEvent
	toolCallIDMap map[string]string // 存储 tool_name -> tool_call_id 的映射
}

// Info 返回工具信息
func (w *mcpToolWrapper) Info(ctx context.Context) (*schema.ToolInfo, error) {
	var paramsOneOf *schema.ParamsOneOf
	if len(w.mcpTool.Parameters) > 0 {
		var jschema jsonschema.Schema
		if err := json.Unmarshal(w.mcpTool.Parameters, &jschema); err == nil {
			paramsOneOf = schema.NewParamsOneOfByJSONSchema(&jschema)
		}
	}
	return &schema.ToolInfo{
		Name:        w.mcpTool.Name,
		Desc:        w.mcpTool.Description,
		Extra:       make(map[string]any),
		ParamsOneOf: paramsOneOf,
	}, nil
}

// InvokableRun 执行工具调用
// 在这里处理 tool_call 和 tool_result 事件的发送
func (w *mcpToolWrapper) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	// 从 toolCallIDMap 中获取 tool_call_id（通过 tool_name 查找）
	var toolCallID string
	if w.toolCallIDMap != nil {
		if id, ok := w.toolCallIDMap[w.mcpTool.Name]; ok {
			toolCallID = id
		}
	}

	// 解析参数
	var input map[string]interface{}
	var args map[string]interface{}
	if argumentsInJSON != "" {
		if err := json.Unmarshal([]byte(argumentsInJSON), &input); err != nil {
			return "", fmt.Errorf("failed to parse arguments JSON: %w", err)
		}
		args = input
	} else {
		input = make(map[string]interface{})
		args = make(map[string]interface{})
	}

	// 发送 tool_call 事件
	if w.eventChan != nil {
		w.eventChan <- &StreamEvent{
			Type: "tool_call",
			Content: map[string]interface{}{
				"id":        toolCallID,
				"name":      w.mcpTool.Name,
				"arguments": args,
			},
		}
	}

	// 调用 MCP 工具
	result, err := w.mcpClient.CallTool(ctx, w.mcpTool.Name, input)
	if err != nil {
		// 发送 tool_result 错误事件
		if w.eventChan != nil {
			w.eventChan <- &StreamEvent{
				Type: "tool_result",
				Content: map[string]interface{}{
					"id":        toolCallID,
					"tool_name": w.mcpTool.Name,
					"error":     err.Error(),
				},
			}
		}
		return "", fmt.Errorf("MCP tool call failed: %w", err)
	}

	// 发送 tool_result 事件
	if w.eventChan != nil {
		w.eventChan <- &StreamEvent{
			Type: "tool_result",
			Content: map[string]interface{}{
				"id":        toolCallID,
				"tool_name": w.mcpTool.Name,
				"result":    result,
			},
		}
	}

	// 返回结果
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("failed to marshal result: %w", err)
	}
	return string(resultJSON), nil
}

// convertMCPToolsToEinoTools 将 MCP tools 转换为 Eino 的 InvokableTool 格式
// 返回 tools 列表和 toolCallIDMap（用于在 InvokableRun 中查找 tool_call_id）
func (s *ChatService) convertMCPToolsToEinoTools(ctx context.Context, mcpTools []mcp.Tool, mcpClient *mcp.Client, eventChan chan<- *StreamEvent) ([]tool.BaseTool, map[string]string) {
	einoTools := make([]tool.BaseTool, 0, len(mcpTools))
	toolCallIDMap := make(map[string]string) // 存储 tool_name -> tool_call_id 的映射

	for _, t := range mcpTools {
		wrapper := &mcpToolWrapper{
			mcpTool:       t,
			mcpClient:     mcpClient,
			eventChan:     eventChan,
			toolCallIDMap: toolCallIDMap,
		}
		einoTools = append(einoTools, wrapper)
	}
	return einoTools, toolCallIDMap
}
