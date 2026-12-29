OrderPin ISO Worker 2.4.0 - Windows 11 x64, system Microsoft Edge, Windows PowerShell 5.1
Existing 2.0-2.2 AI installs: pause in CRM, wait for zero running jobs, then run Upgrade.cmd
once and resume in CRM. Existing credentials stay in place. New installs use Install.cmd.
Hourly signed application updates via OrderPinISO-Update. Logs in Program Files\OrderPinISO\updates.log.
Changes to dependencies or updater require manual install. Disable the scheduled task to opt out.
Python 3.13 + Browser Use 1.0.12 + OpenAI gpt-4.1. The Go service handles CRM and the isolated browser.
Capture and offline preview are separate from sending. Each discovery job sends public website text, field labels,
and candidate links to the selected provider. API billing applies, including one short setup check.
No Browser Use cloud account or Codex required. Use a dedicated key for a trusted endpoint.
After installation edit config.json and double-click Configure-AI.cmd to apply AI settings only.
Default: https://api.openai.com/v1 and gpt-4.1. Check that the endpoint matches the API key.
Use an HTTP or HTTPS base URL without /chat/completions. Tool calling is required.
HTTP sends API keys and page content in clear text. Use it only on trusted networks.

1. Visit https://releases.luohuagen.xyz/admin#/prospects/discovery as an administrator.
2. Add one device per PC, keep the one-time key private. Default concurrency: 2.
3. Extract the entire ZIP to a private local folder. Double-click Install.cmd to create and open config.json.
   Source downloads fetch and verify the service from GitHub Releases before installation.
4. Set worker_key (CRM), base_url, model and api_key. Save and double-click Install.cmd again.
   Approve administrator access. Keep config.json private. Setup downloads uv, Python and dependencies.
   Allow access to files.pythonhosted.org, pypi.org, GitHub release downloads and the model endpoint.
   Check service status and CRM heartbeat. If setup fails, fix the reported error and rerun Install.cmd.
5. Create a batch in CRM. Review results before saving a contact. Disable sleep while running.
   Pause stops new claims. Offline jobs expire after five minutes. No inbound ports required.

Service: OrderPinISO (LocalService, auto start). Logs: C:\ProgramData\OrderPinISO\logs\worker.log
Service status in PowerShell: Get-Service OrderPinISO
Test from elevated PowerShell after installation (no CRM writes):
cd "$env:ProgramFiles\OrderPinISO"
.\OrderPinISO.exe browser-test https://allaypay.com/
.\OrderPinISO.exe ai https://allaypay.com/
The second command uses paid OpenAI calls. Results marked as rule fallback are not AI decisions.
Network: outbound HTTPS to releases.luohuagen.xyz, public HTTP/HTTPS sites and DNS.
For a new key revoke the previous device in CRM, create a new one and rerun Install.cmd.
Uninstall: revoke the device in CRM first, then in elevated PowerShell:
Stop-Service OrderPinISO
Unregister-ScheduledTask -TaskName OrderPinISO-Update -Confirm:$false
sc.exe delete OrderPinISO
Remove only the installed OrderPinISO folder under Program Files (contains worker.key and openai.key)
and its ProgramData logs if no longer needed. Revoke the dedicated OpenAI project key separately.

CRM: save public business answers, review captured fields and run offline previews.
Only explicit per-domain approval can authorize one real HTTPS POST. Check receipts in CRM.
Do not resend unknown outcomes. A website receipt does not prove inbox delivery.
