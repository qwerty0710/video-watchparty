param([Parameter(Mandatory=$true)][ValidateSet('stop','start','pause','unpause','restart')][string]$Action,[Parameter(Mandatory=$true)][ValidateSet('postgres','redis','kafka','worker','clickhouse','media','mailpit')][string]$Service)
$ErrorActionPreference='Stop'
Set-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
& docker compose $Action $Service
if($LASTEXITCODE -ne 0){throw "Docker fault command failed: $Action $Service"}
Write-Output "Applied $Action to $Service. Inspect state and revalidate authority; replay uses existing event IDs."
