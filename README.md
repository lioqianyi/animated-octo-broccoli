# go-ai-cli

基于 DeepSeek API 的 Go 命令行对话工具。

## 功能
- 多轮对话，保留 system/user/assistant 上下文
- 支持流式输出（stream: true）
- 输入 `/json 内容` 触发结构化输出，并保存到 `result.json`

## 运行
1. 设置环境变量：
   PowerShell: `$env:DEEPSEEK_API_KEY="你的Key"`
2. 运行：
   `go run main.go`
   或编译：
   `go build -o go-ai-cli.exe .`
   `.\go-ai-cli.exe`

## 示例
输入：`/json Go 是一门静态编译语言...`
输出并生成 `result.json`