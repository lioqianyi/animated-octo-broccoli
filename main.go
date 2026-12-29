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

const (
	apiKeyEn = "DEEPSEEK_API_KEY"
	apiURL   = "https://api.deepseek.com/chat/completions"
	model    = "deepseek-chat"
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

// 流式分片结构
type StreamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// ---------- 流式调用 DeepSeek ----------
// 一边逐字打印到终端，一边用 strings.Builder 拼出完整回答返回，供多轮上下文使用
func callDeepSeekStream(messages []Message) (string, error) {
	apiKey := os.Getenv(apiKeyEn)
	if apiKey == "" {
		return "", fmt.Errorf("未设置环境变量 %s，请先设置后再运行", apiKeyEn)
	}

	reqBody := ChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   true, // 开启流式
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
	req.Header.Set("Accept", "text/event-stream")

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 非 200 状态码，读取错误信息并返回
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("API 状态码 %d: %s", resp.StatusCode, string(body))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var fullContent strings.Builder

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var chunk StreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue // 单个分片解析失败跳过，不中断流
		}
		if len(chunk.Choices) > 0 {
			content := chunk.Choices[0].Delta.Content
			fullContent.WriteString(content)
			fmt.Print(content) // 逐字打印效果
		}
	}
	fmt.Println() // 流结束后换行

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("读取流失败: %w", err)
	}

	return fullContent.String(), nil
}

// ---------- 主程序 ----------
func main() {
	systemPrompt := "你是一个简洁、准确的中文 AI 助手，回答尽量控制在三句话以内。"

	messages := []Message{
		{Role: "system", Content: systemPrompt},
	}

	fmt.Println("Go AI CLI 已启动（DeepSeek 流式）。输入问题回车，输入 exit 退出。")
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
		answer, err := callDeepSeekStream(messages)
		if err != nil {
			fmt.Println("调用失败:", err)
			// 失败时移除刚追加的 user 消息，避免污染上下文
			messages = messages[:len(messages)-1]
			continue
		}

		// 注意：流式内容已经在函数里打印过了，这里不再 fmt.Println(answer)
		// 但必须把完整 answer 追加到历史中，保证下一轮仍记得上下文
		messages = append(messages, Message{Role: "assistant", Content: answer})
	}
}
