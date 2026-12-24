# go-ai-cli

一个用 Go 语言调用 DeepSeek API 的最小命令行示例。

## 功能
- 读取环境变量 `DEEPSEEK_API_KEY`
- 向 DeepSeek 发送一条 user 消息
- 打印模型返回的内容

## 运行方式
1. 设置环境变量：
   ```powershell
   setx DEEPSEEK_API_KEY "你的DeepSeek Key"