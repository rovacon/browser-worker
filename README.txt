OrderPin ISO Worker 2.0 - Windows 11 x64, system Microsoft Edge, Windows PowerShell 5.1
Python 3.13 + Browser Use 1.0.12 + OpenAI gpt-4.1. The Go service handles CRM and the isolated browser.
Discovery only. No form entry or submission. Each job sends public website text, field labels,
and candidate links to OpenAI for analysis. API billing applies, including one short setup check.
No Browser Use cloud account or Codex required. Use a dedicated OpenAI project key with billing enabled.

1. Visit https://releases.luohuagen.xyz/admin#/prospects/discovery as an administrator.
2. Add one device per PC, keep the one-time key private. Default concurrency: 2.
3. Extract the entire ZIP to a local folder. Double-click Install.cmd and approve administrator access.
   Source downloads fetch and verify the service from GitHub Releases before installation.
4. Paste the CRM key and then your OpenAI API key (hidden). Setup downloads uv, Python and dependencies.
   Allow access to files.pythonhosted.org, pypi.org, GitHub release downloads and api.openai.com.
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
sc.exe delete OrderPinISO
Remove only the installed OrderPinISO folder under Program Files (contains worker.key and openai.key)
and its ProgramData logs if no longer needed. Revoke the dedicated OpenAI project key separately.
