param([switch]$Elevated,[switch]$ConfigureAI,[switch]$Upgrade)
$ErrorActionPreference = 'Stop'
$principal = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    if ($Elevated) { throw 'Administrator permission was not granted.' }
    Write-Host 'Please accept the Windows administrator prompt.'
    $arguments = '-NoProfile -ExecutionPolicy Bypass -File "' + $PSCommandPath + '" -Elevated'
    if ($ConfigureAI) { $arguments += ' -ConfigureAI' }
    if ($Upgrade) { $arguments += ' -Upgrade' }
    $child = Start-Process -FilePath "$PSHOME\powershell.exe" -ArgumentList $arguments -Verb RunAs -Wait -PassThru
    exit $child.ExitCode
}
trap {
    if ($Elevated) {
        Write-Host $_.Exception.Message -ForegroundColor Red
        Write-Host $_.InvocationInfo.PositionMessage
        Read-Host 'Installation failed. Press Enter to close'
        exit 1
    }
    break
}
$serviceName = 'OrderPinISO'
$installDir = Join-Path $env:ProgramFiles 'OrderPinISO'
$logDir = Join-Path $env:ProgramData 'OrderPinISO\logs'
$workerExe = Join-Path $installDir 'OrderPinISO.exe'
$keyFile = Join-Path $installDir 'worker.key'
if (-not [Environment]::Is64BitOperatingSystem) { throw 'Windows x64 is required.' }
$edge = @("C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe","$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe") | Where-Object { Test-Path -LiteralPath $_ }
if (-not $edge) { throw 'Install Microsoft Edge for all users first.' }
$previous = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
if ($previous) {
    $oldService = Get-CimInstance Win32_Service -Filter "Name='OrderPinISO'"
    if ($oldService.PathName.Trim('"') -ne $workerExe -or $oldService.StartName -ne 'NT AUTHORITY\LocalService') { throw 'Service name already used.' }
}
foreach ($name in @('agent.py','requirements-win.txt','Update.ps1','version.txt')) {
    if (!(Test-Path -LiteralPath (Join-Path $PSScriptRoot $name) -PathType Leaf)) { throw "Missing $name. Extract the entire ZIP first." }
}
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$configFile = Join-Path $installDir 'openai.key'
$python = Join-Path $installDir 'venv\Scripts\python.exe'
$agent = Join-Path $installDir 'agent.py'
if ($Upgrade) {
    if (!$previous -or !(Test-Path $python) -or !(Test-Path $configFile) -or !(Test-Path $keyFile)) { throw 'Run Install.cmd first.' }
    if (Test-Path (Join-Path $installDir 'requirements-win.txt')) {
        if ((Get-FileHash (Join-Path $installDir 'requirements-win.txt')).Hash -ne (Get-FileHash (Join-Path $PSScriptRoot 'requirements-win.txt')).Hash) { throw 'Dependency change requires Install.cmd' }
    }
} else {
$inputFile = Join-Path $PSScriptRoot 'config.json'
if (!(Test-Path -LiteralPath $inputFile -PathType Leaf)) { throw 'Copy config.example.json to config.json and edit it before installing.' }
try {
    $settings = [IO.File]::ReadAllText($inputFile) | ConvertFrom-Json
    if ($settings -isnot [pscustomobject]) { throw 'Invalid structure' }
    foreach ($property in $settings.PSObject.Properties) {
        if ($property.Value -isnot [string] -or $property.Name -notin @('worker_key','api_key','model','base_url')) { throw 'Unexpected field' }
    }
} catch { throw 'Invalid config.json. Check the field names, double quotes and commas against config.example.json.' }
$token = ([string]$settings.worker_key).Trim()
if (!$ConfigureAI -and $token -cnotmatch '^opw_[A-Za-z0-9_-]{43}$') { throw 'Set worker_key in config.json to the complete CRM device key.' }
$url = ([string]$settings.base_url).Trim().TrimEnd('/')
$name = ([string]$settings.model).Trim()
$secret = ([string]$settings.api_key).Trim()
if (!$url) { $url = 'https://api.openai.com/v1' }
if (!$name) { $name = 'gpt-4.1' }
if (!$secret -or ($secret + $url + $name) -match '[^\x21-\x7e]') { throw 'Set api_key, base_url and model in config.json. Use printable ASCII without spaces.' }
}
function Read-AIConfig {
    try { $uri = [uri]$url } catch { throw 'Invalid base_url in config.json.' }
    if (!$uri.IsAbsoluteUri -or !$uri.Host -or $uri.UserInfo -or $url -match '[\\?#\s]|/(chat/completions|responses)$' -or
        $uri.Scheme -notin @('http','https') -or $uri.Port -eq 0) {
        throw 'Enter an HTTP or HTTPS base URL without credentials, query, /responses or /chat/completions.'
    }
    if ($uri.Scheme -eq 'http') {
        Write-Warning 'HTTP sends the API key and page text unencrypted. Use only on trusted networks.'
    }
    Write-Host "Testing $name at $url with one short billable request."
    $json = @{base_url=$url;model=$name;key=$secret} | ConvertTo-Json -Compress
    $json | & $python -I -B (Join-Path $PSScriptRoot 'agent.py') --check | Out-Host
    if ($LASTEXITCODE -ne 0) { throw 'AI check failed. Check Base URL, key, model access and tool calling support. Settings unchanged.' }
    return $json
}
function Save-AIConfig([string]$Config) {
    $tmp = Join-Path $installDir ([IO.Path]::GetRandomFileName())
    try {
        [IO.File]::WriteAllText($tmp,$Config,[Text.Encoding]::ASCII)
        if (Test-Path -LiteralPath $configFile) { [IO.File]::Replace($tmp,$configFile,[System.Management.Automation.Language.NullString]::Value) }
        else { [IO.File]::Move($tmp,$configFile) }
    } finally {
        if (Test-Path -LiteralPath $tmp) { Remove-Item -LiteralPath $tmp }
    }
}
if ($ConfigureAI) {
    if (!$previous -or !(Test-Path -LiteralPath $python)) { throw 'Run Install.cmd first.' }
    $config = Read-AIConfig
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'agent.py') -Destination $agent -Force
    Save-AIConfig $config
    Write-Host 'AI settings saved. The next task will use the new endpoint.'
    exit 0
}
$sourceExe = Join-Path $PSScriptRoot 'OrderPinISO.exe'
if (!(Test-Path -LiteralPath $sourceExe -PathType Leaf)) {
    Write-Host 'Source checkout detected. Downloading the Windows x64 service from GitHub Releases...'
    New-Item -ItemType Directory -Force -Path $installDir | Out-Null
    $sourceExe = Join-Path $installDir 'OrderPinISO.download'
    Invoke-WebRequest -UseBasicParsing 'https://github.com/rovacon/browser-worker/releases/download/worker-v2.4.1/OrderPinISO.exe' -OutFile $sourceExe
    if ((Get-FileHash -LiteralPath $sourceExe -Algorithm SHA256).Hash -ne 'a47affb37323ef6628be4eb71f94877a709aaeca14c805d2a19cf2e4ddea9ba7') {
        throw 'Worker checksum failed. Download the full Windows release ZIP and retry.'
    }
}
function Invoke-Checked {
    param([string]$Tool, [string[]]$Parameters)
    & $Tool @Parameters
    if ($LASTEXITCODE -ne 0) { throw "Command failed: $Tool" }
}
if (!$Upgrade) {
Write-Host 'Installing Python 3.13 and Browser Use. Initial setup may take several minutes.'
New-Item -ItemType Directory -Force -Path $installDir,$logDir | Out-Null
$env:UV_PYTHON_INSTALL_DIR = Join-Path $installDir 'python'
$env:UV_NO_CONFIG = '1'
$env:UV_LINK_MODE = 'copy'
$env:UV_HTTP_TIMEOUT = '180'
Remove-Item Env:UV_PYTHON_PREFERENCE -ErrorAction SilentlyContinue
$uvDir = Join-Path $installDir 'tools'
$archive = Join-Path $installDir 'uv.zip'
$venv = Join-Path $installDir 'venv'
$python = Join-Path $venv 'Scripts\python.exe'
Invoke-WebRequest -UseBasicParsing 'https://files.pythonhosted.org/packages/c9/e9/adf7a12136573937d12ac189569e2e90e7fad18b458192083df6986f3013/uv-0.10.9-py3-none-win_amd64.whl' -OutFile $archive
if ((Get-FileHash $archive -Algorithm SHA256).Hash -ne 'af79552276d8bd622048ab2d67ec22120a6af64d83963c46b1482218c27b571f') { throw 'uv checksum failed.' }
Expand-Archive -LiteralPath $archive -DestinationPath $uvDir -Force
$uv = (Get-ChildItem $uvDir -Filter 'uv.exe' -Recurse | Select-Object -First 1).FullName
if (!$uv) { throw 'uv.exe missing' }
Invoke-Checked $uv @('venv','--allow-existing','--python','3.13','--managed-python',$venv)
Invoke-Checked $uv @('pip','install','--python',$python,'--require-hashes','--only-binary',':all:','-r',(Join-Path $PSScriptRoot 'requirements-win.txt'))
$config = Read-AIConfig
}
if ((Get-ScheduledTask -TaskName 'OrderPinISO-Update' -ErrorAction SilentlyContinue).State -eq 'Running') { throw 'Update in progress. Try again later.' }
if ($previous) {
    $proc = if ($oldService.ProcessId) { Get-Process -Id $oldService.ProcessId -ErrorAction SilentlyContinue }
    Stop-Service -Name $serviceName
    if ($proc -and !$proc.WaitForExit(30000)) { throw 'Timed out waiting for the old worker process to exit' }
}
foreach ($file in @('Update.ps1','version.txt','requirements-win.txt')) {
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot $file) -Destination $installDir -Force
}
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'agent.py') -Destination $agent -Force
Copy-Item -LiteralPath $sourceExe -Destination $workerExe -Force
if ($sourceExe -eq (Join-Path $installDir 'OrderPinISO.download')) { Remove-Item -LiteralPath $sourceExe }
if (-not $previous) {
    $created = Invoke-CimMethod -ClassName Win32_Service -MethodName Create -Arguments @{
        Name = $serviceName
        DisplayName = 'OrderPin ISO Worker'
        PathName = '"' + $workerExe + '"'
        ServiceType = [byte]16
        ErrorControl = [byte]1
        StartMode = 'Automatic'
        StartName = 'NT AUTHORITY\LocalService'
        DesktopInteract = $false
    }
    if ($created.ReturnValue -ne 0) { throw "Service creation failed with code $($created.ReturnValue)" }
}
Invoke-Checked sc.exe @('sidtype',$serviceName,'unrestricted')
Invoke-Checked icacls.exe @($installDir,'/inheritance:r','/grant:r','*S-1-5-18:(OI)(CI)F','*S-1-5-32-544:(OI)(CI)F','NT SERVICE\OrderPinISO:(OI)(CI)RX')
Invoke-Checked icacls.exe @($logDir,'/grant:r','NT SERVICE\OrderPinISO:(OI)(CI)M')
if (!$Upgrade) {
[System.IO.File]::WriteAllText($keyFile,$token,[System.Text.Encoding]::ASCII)
Save-AIConfig $config
$config = $null
$token = $null
}
Invoke-Checked sc.exe @('failure',$serviceName,'reset=','86400','actions=','restart/10000/restart/30000/restart/60000')
Invoke-Checked sc.exe @('failureflag',$serviceName,'1')
Start-Service -Name $serviceName
$action = New-ScheduledTaskAction -Execute "$PSHOME\powershell.exe" -Argument ('-NoProfile -NonInteractive -ExecutionPolicy Bypass -File "' + (Join-Path $installDir 'Update.ps1') + '"')
$trigger = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(5) -RepetitionInterval (New-TimeSpan -Hours 1)
$options = New-ScheduledTaskSettingsSet -StartWhenAvailable -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Minutes 25) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
Register-ScheduledTask -TaskName 'OrderPinISO-Update' -Action $action -Trigger $trigger -Settings $options -User 'SYSTEM' -RunLevel Highest -Force | Out-Null
Get-Service -Name $serviceName
Write-Host 'Installed. Check the device heartbeat in CRM. Logs:' $logDir
