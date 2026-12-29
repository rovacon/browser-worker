# OrderPin Browser Worker

Windows 服务从 CRM 领取官网检查任务，通过 Edge、Python Browser Use 和 OpenAI 识别联系表单、回电入口及公开邮箱。Go 负责队列、心跳、浏览器网络限制和规则补查。可在 CRM 查看采集截图、字段与 AI 判断。

### 运营和审批

1. 在官网检查批次打开「运营资料与问题」，输入可公开的商务资料。未知选项留空。资料和截图保存在 CRM，运营答案用于本地预填，不传给模型。
2. 保存后重新打开，选择批量预填，或在企业证据中逐项修改。预填阶段阻断网页的外发请求。动态表单可在断网状态模拟提交事件以核对请求格式。
3. 核实预填截图、内容和目标后，逐站勾选授权并输入域名。最终确认会真实发送一次。服务仅处理可核对的同源 HTTPS 请求，遇到验证、授权、隐藏参数、未知格式等请人工处理。
4. 预览有效期 24 小时，批准后 30 分钟内可领一次许可。明确的成功回执和编号可标记网站已受理，无法证明收件人已阅读。页面提示或结果未知需人工核实，不要重复发送。

## Windows x64 安装

下载 [Windows 安装包](https://github.com/rovacon/browser-worker/releases/latest/download/OrderPin-ISO-Worker.zip) 或仓库源码，全部解压到本机个人目录。源码版会从 GitHub Releases 下载并校验服务程序，无需自行编译。

1. 首次双击 Install.cmd 会生成并打开同目录的 config.json。也可以提前复制 config.example.json 并改名为 config.json。
2. 填写 worker_key（CRM 设备密钥）、base_url（模型接口基础地址）、model（模型名称）和 api_key（模型密钥）。保存并关闭记事本。
3. 再次双击 Install.cmd，允许管理员权限。安装器直接读取文件，无需在终端输入密钥。请勿分享填写后的配置文件或将其提交到仓库。安装后可将其移至安全位置。

## 自动更新

已有 2.0–2.2 AI 版设备先在 CRM 暂停领取，等待运行数归零。将最新版安装包解压到新目录，双击 `Upgrade.cmd` 并同意管理员权限，随后在 CRM 恢复设备。此步骤保留原有密钥和模型配置。全新安装会直接启用自动更新。

Windows 计划任务 `OrderPinISO-Update` 首次在 5 分钟后运行，随后每小时检查 GitHub 最新正式版。只接受签名有效、版本更高且 SHA-256 匹配的程序包。更新前等待任务回传，最多等待 12 分钟。启动检查失败时恢复上一版。更新文件为 OrderPinISO.exe、agent.py、version.txt，依赖或更新器变更需要手动安装。

更新记录在 `C:\Program Files\OrderPinISO\updates.log`。在任务计划程序中可以手动运行、禁用或启用此任务。卸载步骤见 README.txt。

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
Compress-Archive -Path OrderPinISO.exe,Install.cmd,Configure-AI.cmd,Upgrade.cmd,Install.ps1,Update.ps1,version.txt,config.example.json,agent.py,requirements-win.txt,README.txt -DestinationPath OrderPin-ISO-Worker.zip -Force
```

发布时先更新 version.txt。签名机运行 `python3 sign-release.py OrderPin-ISO-Worker.zip`，将生成的 update.json 与 ZIP 一起放入对应版本的 GitHub Release，标签为 v 加版本号。签名私钥由发布者单独保存，禁止上传仓库。发布前以预发布包运行 Windows 工作流的手动验证，确认通过后再设为最新正式版。

## 安装与测试

按 [Windows 安装说明](README.txt) 解压构建出的安装包并运行 Install.cmd。安装程序会下载 Python 3.13 和锁定版本的依赖，发出一次模型验证请求，可能产生费用。

在安装了依赖的 Python 环境中运行 `python -m unittest test_agent` 可测试决策逻辑，无需真实密钥。请勿提交设备密钥、API Key 或运行日志。
