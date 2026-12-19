param(
    [string] $Package = '.tmp/published-v032/xp2p_0.3.2_amd64.deb',
    [switch] $KeepEnvironment
)

$ErrorActionPreference = 'Stop'
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$reportRoot = Join-Path $repoRoot ".logs\tests\3xui-xhttp-$stamp"
New-Item -ItemType Directory -Force $reportRoot | Out-Null
$env:XP2P_3XUI_REPORT_ROOT = $reportRoot
$env:XP2P_TEST_FAILURE_JOURNAL = Join-Path $reportRoot 'failures.log'
$packagePath = (Resolve-Path (Join-Path $repoRoot $Package)).Path
$env:XP2P_TEST_DEB_PACKAGE = $Package
$env:GOMAXPROCS = '2'
$env:GOFLAGS = '-p=2 -buildvcs=false'
$env:GOOS = $null
$env:GOARCH = $null
$env:PYTHONUNBUFFERED = '1'
$python = $env:XP2P_TEST_PYTHON
if (-not $python) { $python = Join-Path $repoRoot '.tmp\mux-host-tests\Scripts\python.exe' }
$testExit = 1
$environmentExit = 0
Push-Location $repoRoot
try {
    make up-deb12 *>> (Join-Path $reportRoot 'environment.log')
    if ($LASTEXITCODE -ne 0) { throw 'Debian test topology startup failed' }
    & $python -m pytest tests\host\linux\test_external_subscription_3xui_xhttp.py -vv -s -x 2>&1 |
        Tee-Object -FilePath (Join-Path $reportRoot 'pytest.log') | Out-Null
    $testExit = $LASTEXITCODE
} finally {
    try {
        $session = @{
            test_exit_code = $testExit
            package = $Package
            package_sha256 = (Get-FileHash -LiteralPath $packagePath -Algorithm SHA256).Hash.ToLowerInvariant()
            source_commit = (git rev-parse HEAD)
        }
        $session | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $reportRoot 'session.json') -Encoding UTF8
        & $python scripts\tests\summarize_3xui_xhttp.py $reportRoot
    } finally {
        if (-not $KeepEnvironment) {
            make halt-deb12 *>> (Join-Path $reportRoot 'environment.log')
            $environmentExit = $LASTEXITCODE
        }
        Pop-Location
    }
}
Write-Host "3x-ui XHTTP comparison: tests=$testExit, shutdown=$environmentExit. Report: $reportRoot"
if ($testExit -ne 0) { exit $testExit }
exit $environmentExit
