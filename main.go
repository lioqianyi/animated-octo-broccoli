package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// ---------- 配置 ----------
const (
	apiURL   = "https://api.deepseek.com/chat/completions"
	model    = "deepseek-chat"
	apiKeyEn = "DEEPSEEK_API_KEY"
)

// ---------- 请求/响应结构 ----------
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type ChatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// ---------- 调用 DeepSeek ----------
func callDeepSeek(messages []Message) (string, error) {
	apiKey := os.Getenv(apiKeyEn)
	if apiKey == "" {
		return "", fmt.Errorf("未设置环境变量 %s，请先设置后再运行", apiKeyEn)
	}

	reqBody := ChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   false,
	}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	req, err := http.NewRequest("POST", apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}

	var chatResp ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return "", fmt.Errorf("解析响应失败: %w，原始响应: %s", err, string(body))
	}

	if chatResp.Error != nil {
		return "", fmt.Errorf("API 错误: %s", chatResp.Error.Message)
	}
	if len(chatResp.Choices) == 0 {
		return "", fmt.Errorf("API 未返回回答，原始响应: %s", string(body))
	}

	return chatResp.Choices[0].Message.Content, nil
}

// ---------- 主程序 ----------
func main() {
	// 系统提示词：体现 system 角色
	systemPrompt := "你是一个简洁、准确的中文 AI 助手，回答尽量控制在三句话以内。"

	// 对话历史：包含 system / user / assistant
	messages := []Message{
		{Role: "system", Content: systemPrompt},
	}

	fmt.Println("Go AI CLI 已启动（DeepSeek）。输入问题回车，输入 exit 退出。")
	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Print("\n你: ")
		input, err := reader.ReadString('\n')
		if err != nil {
			fmt.Println("\n读取输入结束，退出。")
			break
		}
		question := strings.TrimSpace(input)
		if question == "" {
			continue
		}
		if strings.EqualFold(question, "exit") || strings.EqualFold(question, "quit") {
			fmt.Println("再见！")
			break
		}

		// 追加 user 消息
		messages = append(messages, Message{Role: "user", Content: question})

		fmt.Print("AI: ")
		answer, err := callDeepSeek(messages)
		if err != nil {
			fmt.Println("调用失败:", err)
			// 失败时移除刚追加的 user 消息，避免污染上下文
			messages = messages[:len(messages)-1]
			continue
		}
		fmt.Println(answer)

		// 追加 assistant 消息，保留上下文
		messages = append(messages, Message{Role: "assistant", Content: answer})
	}
}
