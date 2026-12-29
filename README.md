# OrderPin Browser Worker

Windows 服务从 CRM 领取官网检查任务，通过 Edge、Python Browser Use 和 OpenAI 识别联系表单、回电入口及公开邮箱。Go 负责队列、心跳、浏览器网络限制和规则补查。当前版本只检查页面，不填写或提交表单。

## Windows x64 安装

下载 [Windows 安装包](https://github.com/rovacon/browser-worker/releases/latest/download/OrderPin-ISO-Worker.zip) 或仓库源码，全部解压后双击 Install.cmd，允许管理员权限。源码版会从 GitHub Releases 下载并校验服务程序，无需自行编译。准备好 CRM 设备密钥和 OpenAI API Key，按提示依次输入。

## 更改 AI 地址

已安装 2.0 系列的设备可以直接在新解压的文件夹内双击 `Configure-AI.cmd`，无需重新安装或填写 CRM 密钥。Base URL 默认是 `https://api.openai.com/v1`，模型默认是 `gpt-4.1`。直接回车保留提示中的当前值。每次修改都要输入目标服务对应的 Key。

只填写基础路径，例如 `https://gateway.example.com/v1`，不要附加 `/chat/completions` 或 `/responses`。远程服务使用 HTTPS，本机可用 `http://127.0.0.1:端口/v1`。兼容服务需支持 Chat Completions 和工具调用。请确认服务可信，模型请求会携带密钥及公开网页内容。检查成功后下一项任务生效。

## 手动构建

在仓库根目录使用 Go 1.26.2 和 PowerShell 执行以下命令。

```powershell
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go test ./...
go build -buildvcs=false -trimpath -ldflags="-s -w" -o OrderPinISO.exe .
Compress-Archive -Path OrderPinISO.exe,Install.cmd,Configure-AI.cmd,Install.ps1,agent.py,requirements-win.txt,README.txt -DestinationPath OrderPin-ISO-Worker.zip -Force
```

## 安装与测试

按 [Windows 安装说明](README.txt) 解压构建出的安装包并运行 Install.cmd。安装程序会下载 Python 3.13 和锁定版本的依赖，发出一次模型验证请求，可能产生费用。

在安装了依赖的 Python 环境中运行 `python -m unittest test_agent` 可测试决策逻辑，无需真实密钥。请勿提交设备密钥、API Key 或运行日志。
