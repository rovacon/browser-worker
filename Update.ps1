#Requires -RunAsAdministrator
param([string]$Release = 'latest')
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$dir = $PSScriptRoot
$base = 'https://github.com/rovacon/browser-worker/releases'
$marker = Join-Path $dir 'update.request'
$ready = Join-Path $env:ProgramData 'OrderPinISO\logs\update.ready'
$versionFile = Join-Path $dir 'version.txt'
$runtime = @('OrderPinISO.exe','agent.py','version.txt')
$backup = Join-Path $dir 'previous'
$pending = Join-Path $dir 'rollback.pending'
function Record([string]$message) {
    Add-Content -LiteralPath (Join-Path $dir 'updates.log') -Value "$(Get-Date -Format s) $message" -Encoding UTF8
    Write-Host $message
}
function Stop-Worker {
    $processId = (Get-CimInstance Win32_Service -Filter "Name='OrderPinISO'").ProcessId
    $proc = if ($processId) { Get-Process -Id $processId -ErrorAction SilentlyContinue }
    Stop-Service OrderPinISO
    if ($proc -and !$proc.WaitForExit(30000)) { throw 'Timed out waiting for the worker process to exit' }
}
function Install-Runtime([string]$Source) {
    Stop-Worker
    foreach ($file in $runtime) {
        for ($attempt = 0; ; $attempt++) {
            try {
                Copy-Item -LiteralPath (Join-Path $Source $file) -Destination $dir -Force
                break
            } catch [IO.IOException] {
                if ($attempt -ge 15) { throw }
                Start-Sleep -Seconds 1
            }
        }
    }
    Start-Service OrderPinISO
}
function Restore-Worker {
    Install-Runtime $backup
    Remove-Item -LiteralPath $pending
    Record 'Previous version restored'
}
$lock = [IO.File]::Open((Join-Path $dir 'update.lock'),'OpenOrCreate','ReadWrite','None')
$stage = Join-Path $dir ([guid]::NewGuid().ToString('N'))
try {
    if (Test-Path $pending) { Restore-Worker; return }
    if ((Get-Service OrderPinISO).Status -ne 'Running') { return }
    if ($Release -eq 'latest') { $manifest = "$base/latest/download/update.json" }
    elseif ($Release -match '^\d+\.\d+\.\d+$') { $manifest = "$base/download/v$Release/update.json" }
    else { throw 'Invalid version' }
    New-Item -Type Directory -Path $stage | Out-Null
    $metadata = Join-Path $stage 'update.json'
    Invoke-WebRequest -UseBasicParsing -Uri $manifest -TimeoutSec 45 -OutFile $metadata
    $signed = [IO.File]::ReadAllText($metadata) | ConvertFrom-Json
    $payload = [Convert]::FromBase64String($signed.payload)
    $signature = [Convert]::FromBase64String($signed.signature)
    $rsa = [Security.Cryptography.RSA]::Create()
    $rsa.FromXmlString('<RSAKeyValue><Modulus>ut2/h49QpI2N1/iEa3oLswHf02PENVPgzAHW8UD3phia1Yg/ebx76jI8Mejle+PqBubPQE5swn4oc/q0supirI9ZEspkGda6Sew04sd9eT/II7cE+zRbzSopsQ0lF79uEcfvr+n8z5obPEe8xt4JkFVtOukJUXv+eY57h2rVtvBbG94EvOIcVdjtCbh08qeacPOvzBekfYpBunAocP6QwJd1SfUXkvOGPDjvNraOay38k/xI7xjuz1S9ZPWrImLgRpsbIeu8l7MSG52bIzVSZ0oCGqTfCBO6BMwvfOvLR5s06yIPvC2x6xMD6nkvmPpt2tEpIyMuDvwc1rrwfLJa9MZEccKxvZgkrWIunaqj9bUQ2oWA/0w/Bq3nTt9t3scOxowLMBIfJnpYppCrK+gGHBWrdhlar1N4suQ3oaIQ7pAmJ3dZhr81CtZ7+XoXWGeYLGSDXMEqx6saqIu78CSPB9YUG5SgLYO97L9lGXj6O+JBQunbqcY0SNLPZSZOkhpv</Modulus><Exponent>AQAB</Exponent></RSAKeyValue>')
    if (!$rsa.VerifyData($payload,$signature,[Security.Cryptography.HashAlgorithmName]::SHA256,[Security.Cryptography.RSASignaturePadding]::Pkcs1)) { throw 'Invalid release signature' }
    $info = [Text.Encoding]::UTF8.GetString($payload) | ConvertFrom-Json
    $v = $info.version
    if ($v -notmatch '^\d+\.\d+\.\d+$' -or $info.sha256 -notmatch '^[a-f0-9]{64}$') { throw 'Invalid release metadata' }
    $current = [IO.File]::ReadAllText($versionFile).Trim()
    if ([version]$v -le [version]$current) { Record "Already current: $current"; return }
    $zip = Join-Path $stage 'release.zip'
    Invoke-WebRequest -UseBasicParsing -Uri "$base/download/v$v/OrderPin-ISO-Worker.zip" -OutFile $zip -TimeoutSec 180
    if ((Get-FileHash $zip).Hash -ne $info.sha256) { throw 'Invalid release checksum' }
    Expand-Archive -LiteralPath $zip -DestinationPath $stage -Force
    if ([IO.File]::ReadAllText((Join-Path $stage 'version.txt')).Trim() -ne $v) { throw 'Invalid package version' }
    foreach ($file in @('requirements-win.txt','Update.ps1')) {
        if ((Get-FileHash (Join-Path $stage $file)).Hash -ne (Get-FileHash (Join-Path $dir $file)).Hash) {
            throw "Manual install required for $v (changed $file)"
        }
    }
    $nonce = [guid]::NewGuid().ToString('N')
    [IO.File]::WriteAllText($marker,$nonce)
    $deadline = (Get-Date).AddMinutes(12)
    while (!(Test-Path $ready) -or (Get-Content -Raw -LiteralPath $ready -ErrorAction SilentlyContinue) -ne $nonce) {
        if ((Get-Date) -gt $deadline) { throw 'Worker still busy, retry next hour' }
        Start-Sleep 2
    }
    New-Item -Type Directory -Path $backup -Force | Out-Null
    foreach ($file in $runtime) { Copy-Item -LiteralPath (Join-Path $dir $file) -Destination $backup -Force }
    [IO.File]::WriteAllText($pending,$current)
    Install-Runtime $stage
    Start-Sleep 5
    if ((Get-Service OrderPinISO).Status -ne 'Running') { throw 'Worker failed startup check' }
    Remove-Item -LiteralPath $pending
    Record "Updated $current to $v"
} catch {
    Record "Update error: $($_.Exception.Message)"
    if (Test-Path $pending) { Restore-Worker }
    throw
} finally {
    Remove-Item -LiteralPath $marker -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue
    $lock.Dispose()
}
