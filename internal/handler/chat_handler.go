package handler

import (
	"encoding/json"
	"fmt"
	"net/http"

	"chat/internal/model"
	"chat/internal/service"

	"github.com/gin-gonic/gin"
)

type ChatHandler struct {
	service *service.ChatService
}

func NewChatHandler(service *service.ChatService) *ChatHandler {
	return &ChatHandler{
		service: service,
	}
}

func (h *ChatHandler) StreamChat(c *gin.Context) {
	var req model.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// 设置SSE响应头
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // 禁用nginx缓冲

	// 获取flusher
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Streaming not supported"})
		return
	}

	// 创建上下文
	ctx := c.Request.Context()

	// 获取事件流和错误通道
	eventChan, errChan := h.service.StreamChat(ctx, &req)

	// 使用 select 同时监听事件和错误
	for {
		select {
		case err, ok := <-errChan:
			if ok && err != nil {
				// 如果发生错误，返回500
				c.AbortWithStatus(http.StatusInternalServerError)
				return
			}
			if !ok {
				// 错误通道已关闭，继续处理事件
				errChan = nil
			}
		case event, ok := <-eventChan:
			if !ok {
				// 事件通道已关闭，发送结束标记
				fmt.Fprintf(c.Writer, "data: [DONE]\n\n")
				flusher.Flush()
				return
			}
			data, err := json.Marshal(event)
			if err != nil {
				continue
			}
			// SSE格式: data: {json}\n\n
			fmt.Fprintf(c.Writer, "data: %s\n\n", string(data))
			flusher.Flush()
		}
	}
}
