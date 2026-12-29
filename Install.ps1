param([switch]$Elevated)
$ErrorActionPreference = 'Stop'
$principal = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    if ($Elevated) { throw 'Administrator permission was not granted.' }
    Write-Host 'Please accept the Windows administrator prompt.'
    $arguments = '-NoProfile -ExecutionPolicy Bypass -File "' + $PSCommandPath + '" -Elevated'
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
foreach ($name in @('agent.py','requirements-win.txt')) {
    if (!(Test-Path -LiteralPath (Join-Path $PSScriptRoot $name) -PathType Leaf)) { throw "Missing $name. Extract the entire ZIP first." }
}
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$sourceExe = Join-Path $PSScriptRoot 'OrderPinISO.exe'
if (!(Test-Path -LiteralPath $sourceExe -PathType Leaf)) {
    Write-Host 'Source checkout detected. Downloading the Windows x64 service from GitHub Releases...'
    New-Item -ItemType Directory -Force -Path $installDir | Out-Null
    $sourceExe = Join-Path $installDir 'OrderPinISO.download'
    Invoke-WebRequest -UseBasicParsing 'https://github.com/rovacon/browser-worker/releases/download/worker-v2.0.0/OrderPinISO.exe' -OutFile $sourceExe
    if ((Get-FileHash -LiteralPath $sourceExe -Algorithm SHA256).Hash -ne 'bfbe2ef4f0a388a468e1a99313ba8c58ae19c5f5e2529871624aad7cde1b1b53') {
        throw 'Worker checksum failed. Download the full Windows release ZIP and retry.'
    }
}
$key = Read-Host 'Paste CRM Worker key (hidden)' -AsSecureString
$token = [System.Net.NetworkCredential]::new('',$key).Password.Trim()
if ($token -notmatch '^opw_[A-Za-z0-9_-]{43}$') { throw 'Invalid key format. Copy the entire worker key.' }
$openai = [System.Net.NetworkCredential]::new('',(Read-Host 'Paste OpenAI API key (hidden)' -AsSecureString)).Password.Trim()
if ($openai -notmatch '^sk-[a-zA-Z0-9_-]{12,}$') { throw 'Invalid OpenAI key format.' }
function Invoke-Checked {
    param([string]$Tool, [string[]]$Parameters)
    & $Tool @Parameters
    if ($LASTEXITCODE -ne 0) { throw "Command failed: $Tool" }
}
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
$agent = Join-Path $installDir 'agent.py'
Write-Host 'Checking OpenAI access with one short request (billable)...'
$openai | & $python -I -B (Join-Path $PSScriptRoot 'agent.py') --check
if ($LASTEXITCODE -ne 0) { throw 'OpenAI check failed. Check API key, billing, gpt-4.1 access and network. Run installer again.' }
if ($previous) { Stop-Service -Name $serviceName }
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'agent.py') -Destination $agent -Force
Copy-Item -LiteralPath $sourceExe -Destination $workerExe -Force
if ($sourceExe -eq (Join-Path $installDir 'OrderPinISO.download')) { Remove-Item -LiteralPath $sourceExe }
if (-not $previous) {
    $created = Invoke-CimMethod -ClassName Win32_Service -MethodName Create -Arguments @{
        Name = $serviceName
        DisplayName = 'OrderPin ISO Worker'
        PathName = '"' + $workerExe + '"'
        ServiceType = [uint32]16
        ErrorControl = [uint32]1
        StartMode = 'Automatic'
        StartName = 'NT AUTHORITY\LocalService'
        DesktopInteract = $false
    }
    if ($created.ReturnValue -ne 0) { throw "Service creation failed with code $($created.ReturnValue)" }
}
Invoke-Checked sc.exe @('sidtype',$serviceName,'unrestricted')
Invoke-Checked icacls.exe @($installDir,'/inheritance:r','/grant:r','*S-1-5-18:(OI)(CI)F','*S-1-5-32-544:(OI)(CI)F','NT SERVICE\OrderPinISO:(OI)(CI)RX')
Invoke-Checked icacls.exe @($logDir,'/grant:r','NT SERVICE\OrderPinISO:(OI)(CI)M')
[System.IO.File]::WriteAllText($keyFile,$token,[System.Text.Encoding]::ASCII)
[System.IO.File]::WriteAllText((Join-Path $installDir 'openai.key'),$openai,[System.Text.Encoding]::ASCII)
$openai = $null
$token = $null
Invoke-Checked sc.exe @('failure',$serviceName,'reset=','86400','actions=','restart/10000/restart/30000/restart/60000')
Invoke-Checked sc.exe @('failureflag',$serviceName,'1')
Start-Service -Name $serviceName
Get-Service -Name $serviceName
Write-Host 'Installed. Check the device heartbeat in CRM. Logs:' $logDir
