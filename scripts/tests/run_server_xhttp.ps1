param(
    [Parameter(Mandatory = $true)][string] $Package,
    [switch] $KeepEnvironment
)

$ErrorActionPreference = 'Stop'
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$logRoot = Join-Path $repoRoot '.logs\tests'
New-Item -ItemType Directory -Force $logRoot | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$logPath = Join-Path $logRoot "server-xhttp-$stamp.log"
$environmentLog = Join-Path $logRoot "server-xhttp-environment-$stamp.log"
$env:XP2P_TEST_FAILURE_JOURNAL = Join-Path $logRoot "server-xhttp-failures-$stamp.log"
$env:XP2P_TEST_DEB_PACKAGE = $Package
$env:XP2P_SERVER_XHTTP_REPORT_ROOT = Join-Path $logRoot "server-xhttp-artifacts-$stamp"
$env:GOMAXPROCS = '2'
$env:GOFLAGS = '-p=2 -buildvcs=false'
$env:GOOS = $null
$env:GOARCH = $null
$env:CGO_ENABLED = $null
$python = $env:XP2P_TEST_PYTHON
if (-not $python) {
    $python = Join-Path $repoRoot '.tmp\mux-host-tests\Scripts\python.exe'
}
$exitCode = 1
$testTargets = @('tests\host\linux\test_server_xhttp.py')
Push-Location $repoRoot
try {
    make up-deb12 *>> $environmentLog
    if ($LASTEXITCODE -ne 0) { throw 'Linux test topology startup failed' }
    & $python -m pytest $testTargets -vv -s -x 2>&1 |
        Tee-Object -FilePath $logPath | Out-Null
    $exitCode = $LASTEXITCODE
} finally {
    if (-not $KeepEnvironment) {
        make halt-deb12 *>> $environmentLog
        if ($LASTEXITCODE -ne 0) { $exitCode = 1 }
    }
    Pop-Location
}
Write-Host "Server XHTTP checks exit=$exitCode. Log: $logPath"
exit $exitCode
