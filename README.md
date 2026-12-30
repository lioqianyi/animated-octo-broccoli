# go-ai-cli

基于 DeepSeek API 的 Go 命令行 AI 对话工具。

## 功能
- 多轮对话，保留 system/user/assistant 上下文
- 支持流式输出（stream: true，解析 SSE 的 delta.content）
- 输入 `/json 内容` 触发严格 JSON 输出，解析并保存为 `result.json`

## 环境变量与运行
PowerShell 设置 Key：
$env:DEEPSEEK_API_KEY="sk-你的真实Key"

运行：
go run main.go

或编译：
go build -o go-ai-cli.exe .
.\go-ai-cli.exe

## Coze FAQ 智能体
- 智能体名称：Go AI CLI 助手
- 知识库名称：go-ai-cli-FAQ（上传 faq.txt）
- 调用方式：自动检索，Top K = 3，最低匹配度 0.5
- 规则：只根据知识库回答；无匹配时统一兜底：
  “抱歉，知识库中暂未找到该问题的答案。请换个问法，或联系管理员补充 FAQ。”

## 测试用例
| 类型 | 输入 | 预期 |
|---|---|---|
| 文档内 | 如何设置 DeepSeek API Key？ | 回答包含 $env:DEEPSEEK_API_KEY |
| 文档内 | 什么是 /json 模式？ | 回答包含 result.json 和严格 JSON |
| 文档内 | 支持流式输出吗？ | 回答包含 stream: true、delta.content、[DONE] |
| 文档外 | 今天北京天气怎么样？ | 统一兜底话术，不自由发挥 |
| 文档外 | 支持 Kubernetes 部署吗？ | 统一兜底话术，不编造 |