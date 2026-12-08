param([ValidateSet('unit','race','integration','frontend','browser','all')][string]$Mode='unit')
$ErrorActionPreference='Stop'
$projectRoot=Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $projectRoot
$go=Join-Path $projectRoot '.tools/go/bin/go.exe'
if(-not(Test-Path -LiteralPath $go)){$go='go'}
function Invoke-Checked([string]$File,[string[]]$Arguments){ & $File @Arguments; if($LASTEXITCODE -ne 0){throw "$File failed with exit code $LASTEXITCODE"} }
if($Mode -in @('unit','all')) {Invoke-Checked $go @('test','./...')}
if($Mode -in @('race','all')) {Invoke-Checked 'docker' @('compose','--profile','test','run','--build','--rm','checks','go','test','-race','./...')}
if($Mode -in @('integration','all')) {Invoke-Checked 'docker' @('compose','--profile','test','run','--build','--rm','-e','RUN_WORKER_INTEGRATION=1','checks','go','test','-race','-count=1','./...')}
if($Mode -in @('frontend','all')) {foreach($task in @('typecheck','test:unit','build')){Invoke-Checked 'node' @('--run',$task)}}
if($Mode -in @('browser','all')) {Invoke-Checked 'node' @('--run','test:e2e')}

