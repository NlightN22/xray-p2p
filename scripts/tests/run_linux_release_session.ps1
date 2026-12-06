param()

$ErrorActionPreference = 'Stop'
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$logRoot = Join-Path $repoRoot '.logs\tests'
New-Item -ItemType Directory -Force $logRoot | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$sessionLog = Join-Path $logRoot "linux-release-session-$stamp.log"
$statePath = Join-Path $logRoot 'linux-release-session-latest.json'
$state = [ordered]@{
    status = 'running'
    started_at = [DateTime]::UtcNow.ToString('o')
    finished_at = $null
    process_id = $PID
    source_sha = (git -C $repoRoot rev-parse HEAD)
    package = $env:XP2P_TEST_DEB_PACKAGE
    package_sha256 = $null
    session_log = $sessionLog
    error = $null
}
if ($state.package) {
    $packagePath = $state.package
    if (-not [IO.Path]::IsPathRooted($packagePath)) {
        $packagePath = Join-Path $repoRoot $packagePath
    }
    $packageStream = [IO.File]::OpenRead($packagePath)
    $sha256 = [Security.Cryptography.SHA256]::Create()
    try {
        $state.package_sha256 = [BitConverter]::ToString($sha256.ComputeHash($packageStream)).Replace('-', '')
    } finally {
        $sha256.Dispose()
        $packageStream.Dispose()
    }
}
$env:GOMAXPROCS = '2'
$env:GOFLAGS = '-p=2'
if (-not $env:XP2P_TEST_PYTHON) {
    $localPython = Join-Path $repoRoot '.tmp\mux-host-tests\Scripts\python.exe'
    if (Test-Path -LiteralPath $localPython) {
        $env:XP2P_TEST_PYTHON = $localPython
    }
}
$state | ConvertTo-Json | Set-Content -LiteralPath $statePath -Encoding UTF8
$exitCode = 0
Push-Location $repoRoot
try {
    make up-deb12 *>> $sessionLog
    if ($LASTEXITCODE -ne 0) { throw 'Linux test topology startup failed' }
    powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot 'run_linux_release_gate.ps1') *>> $sessionLog
    if ($LASTEXITCODE -ne 0) { throw 'Full Linux release gate failed; inspect the failure journal' }
    $state.status = 'passed'
} catch {
    $state.status = 'failed'
    $state.error = $_.Exception.Message
    $exitCode = 1
} finally {
    make halt-deb12 *>> $sessionLog
    if ($LASTEXITCODE -ne 0) {
        $state.status = 'failed'
        $state.error = 'Linux test topology shutdown failed; inspect the session log'
        $exitCode = 1
    }
    $state.finished_at = [DateTime]::UtcNow.ToString('o')
    $state | ConvertTo-Json | Set-Content -LiteralPath $statePath -Encoding UTF8
    Pop-Location
}
Write-Host "Linux release session: $($state.status). State: $statePath"
exit $exitCode
