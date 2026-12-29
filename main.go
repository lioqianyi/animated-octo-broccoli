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

type ResponseFormat struct {
	Type string `json:"type"`
}

type ChatRequest struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	Stream         bool            `json:"stream"`
	ResponseFormat *ResponseFormat `json:"response_format,omitempty"`
}

// 流式分片结构
type StreamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// 非流式响应结构（用于 JSON Mode）
type ChatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// 结构化输出目标
type SummaryResult struct {
	Title   string   `json:"title"`
	Points  []string `json:"points"`
	Summary string   `json:"summary"`
}

// 对可重试错误进行最多 maxRetries 次重试
func doPostWithRetry(jsonData []byte, apiKey string, stream bool, client *http.Client, maxRetries int) (*http.Response, error) {
	var lastErr error

	for attempt := 1; attempt <= maxRetries; attempt++ {
		req, err := http.NewRequest("POST", apiURL, bytes.NewBuffer(jsonData))
		if err != nil {
			return nil, fmt.Errorf("创建请求失败: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+apiKey)
		if stream {
			req.Header.Set("Accept", "text/event-stream")
		}

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			fmt.Printf("第 %d 次请求失败: %v，准备重试...\n", attempt, err)
			time.Sleep(time.Duration(attempt) * time.Second)
			continue
		}

		// 限流或服务端错误才重试
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("API 状态码 %d: %s", resp.StatusCode, string(body))
			if attempt < maxRetries {
				fmt.Printf("第 %d 次收到可重试错误 %d，等待后重试...\n", attempt, resp.StatusCode)
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
			return nil, lastErr
		}

		// 其他状态码（如 401/400/200）直接返回给调用方处理，不重试
		return resp, nil
	}

	return nil, fmt.Errorf("重试 %d 次后仍失败: %w", maxRetries, lastErr)
}

// ---------- 流式调用（Day 1–2 + Day 5 重试） ----------
func callDeepSeekStream(messages []Message) (string, error) {
	apiKey := os.Getenv(apiKeyEn)
	if apiKey == "" {
		return "", fmt.Errorf("未设置环境变量 %s，请先设置后再运行", apiKeyEn)
	}

	reqBody := ChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   true,
	}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := doPostWithRetry(jsonData, apiKey, true, client, 3)
	if err != nil {
		return "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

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
			continue
		}
		if len(chunk.Choices) > 0 {
			content := chunk.Choices[0].Delta.Content
			fullContent.WriteString(content)
			fmt.Print(content)
		}
	}
	fmt.Println()

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("读取流失败: %w", err)
	}

	return fullContent.String(), nil
}

// ---------- JSON Mode 调用（Day 3–4 + Day 5 重试） ----------
func callDeepSeekJSON(messages []Message) (string, error) {
	apiKey := os.Getenv(apiKeyEn)
	if apiKey == "" {
		return "", fmt.Errorf("未设置环境变量 %s，请先设置后再运行", apiKeyEn)
	}

	reqBody := ChatRequest{
		Model:          model,
		Messages:       messages,
		Stream:         false,
		ResponseFormat: &ResponseFormat{Type: "json_object"},
	}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("序列化请求失败: %w", err)
	}

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := doPostWithRetry(jsonData, apiKey, false, client, 3)
	if err != nil {
		return "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API 状态码 %d: %s", resp.StatusCode, string(body))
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

// ---------- 结构化总结并保存 JSON ----------
func summarizeToJSON(text string) error {
	sysPrompt := `你是一个信息提取器。请严格只输出 JSON，不要包含 markdown 代码块或任何额外解释。
JSON 格式必须为：{"title":"标题","points":["要点1","要点2"],"summary":"总结"}`

	msgs := []Message{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: "请总结以下内容：\n" + text},
	}

	raw, err := callDeepSeekJSON(msgs)
	if err != nil {
		return err
	}

	// 容错：有些模型即使要求纯 JSON，也可能包一层 ```json ... ```
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var result SummaryResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return fmt.Errorf("反序列化失败: %w，原始内容: %s", err, raw)
	}

	pretty, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("格式化 JSON 失败: %w", err)
	}

	if err := os.WriteFile("result.json", pretty, 0644); err != nil {
		return fmt.Errorf("写入 result.json 失败: %w", err)
	}

	fmt.Println("✅ 已保存到 result.json：")
	fmt.Println(string(pretty))
	return nil
}

// ---------- 主程序 ----------
func main() {
	systemPrompt := "你是一个简洁、准确的中文 AI 助手，回答尽量控制在三句话以内。"

	messages := []Message{
		{Role: "system", Content: systemPrompt},
	}

	fmt.Println("Go AI CLI 已启动（DeepSeek 流式）。输入问题回车，输入 exit 退出。")
	fmt.Println("输入 /json 文本内容 ，可触发结构化总结并保存为 result.json。")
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

		// 特殊命令：/json 触发结构化输出演示
		if strings.HasPrefix(question, "/json ") {
			text := strings.TrimPrefix(question, "/json ")
			if strings.TrimSpace(text) == "" {
				fmt.Println("请提供要总结的文本，例如：/json Go 是一门静态类型语言，编译快，并发强。")
				continue
			}
			if err := summarizeToJSON(text); err != nil {
				fmt.Println("结构化总结失败:", err)
			}
			continue
		}

		// 普通流式对话
		messages = append(messages, Message{Role: "user", Content: question})

		fmt.Print("AI: ")
		answer, err := callDeepSeekStream(messages)
		if err != nil {
			fmt.Println("调用失败:", err)
			messages = messages[:len(messages)-1]
			continue
		}
		messages = append(messages, Message{Role: "assistant", Content: answer})
	}
}
