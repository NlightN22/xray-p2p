from testinfra.host import Host

from ._sh import run_powershell


def wfp_filter_names(host: Host, name: str) -> list[str]:
    script = f"""
$ErrorActionPreference = 'Stop'
$file = Join-Path $env:TEMP 'xp2p-wfp-filters.xml'
netsh wfp show filters file=$file | Out-Null
$xml = [xml](Get-Content -Raw $file)
Remove-Item $file -ErrorAction SilentlyContinue
$xml.wfpdiag.filters.item | Where-Object {{ $_.displayData.name -eq '{name}' }} | ForEach-Object {{ $_.layerKey }}
"""
    result = run_powershell(host, script, label="wfp_filters")
    return [line.strip() for line in (result.stdout or "").splitlines() if line.strip()]
