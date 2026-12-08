param()
$ErrorActionPreference='Stop'
$projectRoot=Split-Path -Parent $PSScriptRoot
$target=Join-Path $projectRoot '.env'
if(Test-Path -LiteralPath $target){throw '.env already exists. Preserve it; add missing configuration manually.'}
function New-LocalSecret { $bytes=New-Object byte[] 32; $rng=[Security.Cryptography.RandomNumberGenerator]::Create(); try{$rng.GetBytes($bytes)}finally{$rng.Dispose()}; return [Convert]::ToBase64String($bytes) }
$secret=New-LocalSecret
$operator=New-LocalSecret
$content="SECRET=$secret`nOPERATOR_KEY=$operator`nAPP_ORIGIN=http://localhost:8080`nDEMO_MODE=true`n"
[IO.File]::WriteAllText($target,$content,(New-Object Text.UTF8Encoding $false))
Write-Output 'Created .env with random local keys. Keep it private; do not paste it into reports.'
