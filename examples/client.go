package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Messages     []Message `json:"messages"`
	MCPServerURL string    `json:"mcp_server_url,omitempty"`
	Temperature  float64   `json:"temperature,omitempty"`
	MaxTokens    int       `json:"max_tokens,omitempty"`
}

type StreamEvent struct {
	Type    string      `json:"type"`
	Content interface{} `json:"content"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run client.go <your_message>")
		os.Exit(1)
	}

	message := os.Args[1]
	url := "http://localhost:8080/api/v1/chat/stream"

	reqBody := ChatRequest{
		Messages: []Message{
			{Role: "user", Content: message},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		fmt.Printf("Error marshaling request: %v\n", err)
		os.Exit(1)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		os.Exit(1)
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Error making request: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error: Status %d, Body: %s\n", resp.StatusCode, string(body))
		os.Exit(1)
	}

	// 读取SSE流
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		// SSE格式: data: {json}
		if len(line) > 6 && line[:6] == "data: " {
			data := line[6:]
			if data == "[DONE]" {
				fmt.Println("\n[DONE]")
				break
			}

			var event StreamEvent
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				fmt.Printf("Error parsing event: %v\n", err)
				continue
			}

			switch event.Type {
			case "message":
				fmt.Print(event.Content)
			case "thinking":
				fmt.Printf("\n[思考] %v\n", event.Content)
			case "tool_call":
				if content, ok := event.Content.(map[string]interface{}); ok {
					fmt.Printf("\n[工具调用] %s\n", content["name"])
				}
			case "tool_result":
				if content, ok := event.Content.(map[string]interface{}); ok {
					fmt.Printf("[工具结果] %v\n", content["result"])
				}
			case "tool_list":
				if content, ok := event.Content.(map[string]interface{}); ok {
					fmt.Printf("[可用工具数] %v\n", content["tools"])
				}
			case "error":
				fmt.Printf("\n[错误] %v\n", event.Content)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Printf("Error reading stream: %v\n", err)
	}
}

