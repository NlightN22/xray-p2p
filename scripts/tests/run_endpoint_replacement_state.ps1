param(
    [Parameter(Mandatory = $true)][string] $Package,
    [ValidateSet('all', 'staged', 'running')][string] $Scenario = 'all',
    [switch] $KeepEnvironment
)

$ErrorActionPreference = 'Stop'
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$logRoot = Join-Path $repoRoot '.logs\tests'
New-Item -ItemType Directory -Force $logRoot | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$logPath = Join-Path $logRoot "endpoint-replacement-$stamp.log"
$environmentLog = Join-Path $logRoot "endpoint-replacement-environment-$stamp.log"
$env:XP2P_TEST_FAILURE_JOURNAL = Join-Path $logRoot "endpoint-replacement-failures-$stamp.log"
$env:XP2P_TEST_DEB_PACKAGE = $Package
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
$testTarget = 'tests\host\linux\test_endpoint_replacement_state.py'
if ($Scenario -ne 'all') {
    $testTarget += "::test_endpoint_replacement_ignores_stale_generated_state[$Scenario]"
}
Push-Location $repoRoot
try {
    make up-deb12 *>> $environmentLog
    if ($LASTEXITCODE -ne 0) { throw 'Linux test topology startup failed' }
    & $python -m pytest $testTarget -vv -s 2>&1 |
        Tee-Object -FilePath $logPath | Out-Null
    $exitCode = $LASTEXITCODE
} finally {
    if (-not $KeepEnvironment) {
        make halt-deb12 *>> $environmentLog
        if ($LASTEXITCODE -ne 0) { $exitCode = 1 }
    }
    Pop-Location
}
Write-Host "Endpoint replacement checks exit=$exitCode. Log: $logPath"
exit $exitCode
