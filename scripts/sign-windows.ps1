param(
  [Parameter(Mandatory = $true)]
  [string]$Archive,
  [Parameter(Mandatory = $true)]
  [string]$PfxPath,
  [Parameter(Mandatory = $true)]
  [string]$PfxPassword
)

$ErrorActionPreference = "Stop"
$work = Join-Path ([IO.Path]::GetTempPath()) ("model-server-wizard-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
try {
  tar -xzf $Archive -C $work
  $binary = Get-ChildItem $work -Filter model-server-wizard.exe -Recurse -File | Select-Object -First 1
  if (-not $binary) { throw "model-server-wizard.exe not found in $Archive" }

  $signtool = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\signtool.exe" |
    Sort-Object FullName -Descending |
    Select-Object -First 1
  if (-not $signtool) { throw "Windows SDK signtool.exe not found" }

  & $signtool.FullName sign /f $PfxPath /p $PfxPassword `
    /fd SHA256 /td SHA256 /tr http://timestamp.digicert.com $binary.FullName
  if ($LASTEXITCODE -ne 0) { throw "signtool sign failed" }
  & $signtool.FullName verify /pa /v $binary.FullName
  if ($LASTEXITCODE -ne 0) { throw "signtool verify failed" }

  $packageDir = Get-ChildItem $work -Directory | Select-Object -First 1
  tar -C $work -czf $Archive $packageDir.Name
  $hash = (Get-FileHash $Archive -Algorithm SHA256).Hash.ToLowerInvariant()
  "$hash  $Archive" | Out-File "$Archive.sha256" -Encoding ascii
  Write-Host "signed $Archive"
} finally {
  Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
