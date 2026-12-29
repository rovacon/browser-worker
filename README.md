# OrderPin Browser Worker

Windows 服务从 CRM 领取官网检查任务，通过 Edge、Python Browser Use 和 OpenAI 识别联系表单、回电入口及公开邮箱。Go 负责队列、心跳、浏览器网络限制和规则补查。当前版本只检查页面，不填写或提交表单。

## Windows x64 安装

下载 [Windows 安装包](https://github.com/rovacon/browser-worker/releases/latest/download/OrderPin-ISO-Worker.zip) 或仓库源码，全部解压到本机个人目录。源码版会从 GitHub Releases 下载并校验服务程序，无需自行编译。

1. 首次双击 Install.cmd 会生成并打开同目录的 config.json。也可以提前复制 config.example.json 并改名为 config.json。
2. 填写 worker_key（CRM 设备密钥）、base_url（模型接口基础地址）、model（模型名称）和 api_key（模型密钥）。保存并关闭记事本。
3. 再次双击 Install.cmd，允许管理员权限。安装器直接读取文件，无需在终端输入密钥。请勿分享填写后的配置文件或将其提交到仓库。安装后可将其移至安全位置。

## 更改 AI 地址

已安装的设备只需编辑解压目录中的 config.json，然后双击 Configure-AI.cmd。此模式忽略 worker_key，无需重新安装。请确认 base_url 和 api_key 属于同一服务。默认使用 https://api.openai.com/v1 和 gpt-4.1。

只填写基础路径，例如 `https://gateway.example.com/v1` 或 `http://192.168.1.20:8000/v1`，不要附加 `/chat/completions` 或 `/responses`。兼容服务需支持 Chat Completions 和工具调用。HTTP 会明文传输 API Key 和网页内容，建议只在可信内网中使用。检查成功后下一项任务生效。

## 手动构建

在仓库根目录使用 Go 1.26.2 和 PowerShell 执行以下命令。

```powershell
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go test ./...
go build -buildvcs=false -trimpath -ldflags="-s -w" -o OrderPinISO.exe .
Compress-Archive -Path OrderPinISO.exe,Install.cmd,Configure-AI.cmd,Install.ps1,config.example.json,agent.py,requirements-win.txt,README.txt -DestinationPath OrderPin-ISO-Worker.zip -Force
```

## 安装与测试

按 [Windows 安装说明](README.txt) 解压构建出的安装包并运行 Install.cmd。安装程序会下载 Python 3.13 和锁定版本的依赖，发出一次模型验证请求，可能产生费用。

在安装了依赖的 Python 环境中运行 `python -m unittest test_agent` 可测试决策逻辑，无需真实密钥。请勿提交设备密钥、API Key 或运行日志。
