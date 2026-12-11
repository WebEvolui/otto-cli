# Otto CLI installer for Windows.
#   irm https://secondbrain.webevolui.com/cli/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$base = if ($env:OTTO_DOWNLOAD_BASE) { $env:OTTO_DOWNLOAD_BASE } else { 'https://secondbrain.webevolui.com/cli' }
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$asset = "otto-windows-$arch.exe"
$ver = if ($env:OTTO_VERSION) { $env:OTTO_VERSION } else { (Invoke-RestMethod "$base/latest.txt").Trim() }

Write-Host ''
Write-Host '   .---.   ' -ForegroundColor Cyan -NoNewline; Write-Host "Otto CLI $ver"
Write-Host '  ( o o )  ' -ForegroundColor Cyan -NoNewline; Write-Host "installing for windows/$arch" -ForegroundColor DarkGray
Write-Host "   '---'" -ForegroundColor Cyan
Write-Host ''

$dir = if ($env:OTTO_INSTALL_DIR) { $env:OTTO_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\Otto' }
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$tmp = Join-Path $env:TEMP "otto-$([guid]::NewGuid()).exe"
Invoke-WebRequest "$base/$ver/$asset" -OutFile $tmp -UseBasicParsing
$sums = (Invoke-WebRequest "$base/$ver/checksums.txt" -UseBasicParsing).Content
$have = (Get-FileHash $tmp -Algorithm SHA256).Hash.ToLower()
if ($sums -notmatch "$have  $([regex]::Escape($asset))") { Remove-Item $tmp; throw 'Checksum does not match. Nothing was installed.' }
$exe = Join-Path $dir 'otto.exe'
if (Test-Path $exe) { Move-Item $exe "$exe.old" -Force }
Move-Item $tmp $exe -Force
Write-Host "OK Installed $exe" -ForegroundColor Green

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
  [Environment]::SetEnvironmentVariable('Path', "$dir;$userPath", 'User')
  $env:Path = "$dir;$env:Path"
  Write-Host "OK Added $dir to your PATH (open a new terminal)" -ForegroundColor Green
}
Write-Host ''
Write-Host 'Next: otto login'
Write-Host 'Docs: https://secondbrain.webevolui.com/cli.html' -ForegroundColor DarkGray
