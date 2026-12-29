# OrderPin Browser Worker

Windows 服务从 CRM 领取官网检查任务，通过 Edge、Python Browser Use 和 OpenAI 识别联系表单、回电入口及公开邮箱。Go 负责队列、心跳、浏览器网络限制和规则补查。当前版本只检查页面，不填写或提交表单。

## Windows x64 安装

下载 [Windows 安装包](https://github.com/rovacon/browser-worker/releases/latest/download/OrderPin-ISO-Worker.zip) 或仓库源码，全部解压后双击 Install.cmd，允许管理员权限。源码版会从 GitHub Releases 下载并校验服务程序，无需自行编译。准备好 CRM 设备密钥和 OpenAI API Key，按提示依次输入。

## 手动构建

在仓库根目录使用 Go 1.26.2 和 PowerShell 执行以下命令。

```powershell
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go test ./...
go build -buildvcs=false -trimpath -ldflags="-s -w" -o OrderPinISO.exe .
Compress-Archive -Path OrderPinISO.exe,Install.cmd,Install.ps1,agent.py,requirements-win.txt,README.txt -DestinationPath OrderPin-ISO-Worker.zip -Force
```

## 安装与测试

按 [Windows 安装说明](README.txt) 解压构建出的安装包并运行 Install.cmd。安装程序会下载 Python 3.13 和锁定版本的依赖，需要 CRM 设备密钥和已开通计费的 OpenAI API Key。安装时会发出一次模型验证请求。运行时会将公开网页文本、字段和候选链接发送至 OpenAI。

在安装了依赖的 Python 环境中运行 `python -m unittest test_agent` 可测试决策逻辑，无需真实密钥。请勿提交设备密钥、API Key 或运行日志。
