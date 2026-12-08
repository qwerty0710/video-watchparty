param()
$ErrorActionPreference='Stop'
Set-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
& docker compose ps
if($LASTEXITCODE -ne 0){throw 'Docker status failed.'}
foreach($path in @('/health/live','/health/ready')){try{$r=Invoke-WebRequest -Uri ('http://localhost:8080'+$path) -UseBasicParsing -TimeoutSec 5;Write-Output "$path HTTP $($r.StatusCode)"}catch{Write-Output "$path unavailable"}}
