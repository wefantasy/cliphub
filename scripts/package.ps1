[CmdletBinding()]
param(
  [string]$Version = "",
  [string]$Arch = "amd64",
  [switch]$SkipFrontend,
  [switch]$SkipInstaller,
  [string]$OutDir = "dist"
)

$ErrorActionPreference = "Stop"

$RootDir = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
Push-Location $RootDir

try {
  $rawVersion = $Version
  if ([string]::IsNullOrWhiteSpace($rawVersion)) {
    $rawVersion = $env:APP_VERSION
  }
  if ([string]::IsNullOrWhiteSpace($rawVersion)) {
    try {
      $gitTag = (& git describe --tags --exact-match 2>$null)
      if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace($gitTag)) {
        $rawVersion = $gitTag.Trim()
      }
    } catch {}
  }
  if ([string]::IsNullOrWhiteSpace($rawVersion)) {
    $rawVersion = "0.0.1-dev"
  }

  $AppVersion = $rawVersion -replace '^v', ''
  if ($AppVersion -match '^(\d+\.\d+\.\d+)') {
    $NumericVersion = $Matches[1]
  } else {
    $NumericVersion = "0.0.1"
  }
  $WinVersion = "$NumericVersion.0"

  $DistPath = Join-Path $RootDir $OutDir
  $BinDir = Join-Path $RootDir "bin"
  New-Item -ItemType Directory -Force -Path $DistPath, $BinDir | Out-Null

  if (-not $SkipFrontend) {
    if (-not (Get-Command wails3 -ErrorAction SilentlyContinue)) {
      throw "wails3 CLI not found on PATH. Install with: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0"
    }

    $FrontendDist = Join-Path $RootDir "frontend\dist"
    $KeepFile = Join-Path $FrontendDist ".keep"
    $CreatedPlaceholder = $false
    if (-not (Test-Path $FrontendDist) -or @(Get-ChildItem -Force $FrontendDist -ErrorAction SilentlyContinue).Count -eq 0) {
      New-Item -ItemType Directory -Force -Path $FrontendDist | Out-Null
      New-Item -ItemType File -Force -Path $KeepFile | Out-Null
      $CreatedPlaceholder = $true
    }

    try {
      $env:CGO_ENABLED = "0"
      & wails3 generate bindings -ts -i -d frontend/bindings -clean=true .
      if ($LASTEXITCODE -ne 0) { throw "wails3 generate bindings failed" }
    } finally {
      if ($CreatedPlaceholder -and (Test-Path $KeepFile)) {
        Remove-Item -Force $KeepFile -ErrorAction SilentlyContinue
      }
    }

    $NodeModules = Join-Path $RootDir "frontend\node_modules"
    if (-not ($env:SKIP_NPM_INSTALL -eq "1" -and (Test-Path $NodeModules))) {
      & npm --prefix "$RootDir\frontend" ci
      if ($LASTEXITCODE -ne 0) { throw "npm ci failed" }
    }

    & npm --prefix "$RootDir\frontend" run build
    if ($LASTEXITCODE -ne 0) { throw "frontend build failed" }
  }

  $FrontendDistCheck = Join-Path $RootDir "frontend\dist"
  if (-not (Test-Path $FrontendDistCheck) -or @(Get-ChildItem -Force $FrontendDistCheck).Count -eq 0) {
    throw "frontend/dist is missing or empty. Run without -SkipFrontend first."
  }

  $TmpInfo = Join-Path $env:TEMP ("cliphub-info-" + [guid]::NewGuid().ToString("N") + ".json")
  $TmpManifest = Join-Path $env:TEMP ("cliphub-manifest-" + [guid]::NewGuid().ToString("N") + ".xml")
  $SysoPath = Join-Path $RootDir "wails_windows_${Arch}.syso"
  $ExePath = Join-Path $BinDir "ClipHub.exe"

  try {
    (Get-Content -Raw (Join-Path $RootDir "build\windows\info.json.tmpl")) `
      -replace '__VERSION__', $AppVersion `
      -replace '__WIN_VERSION__', $WinVersion |
      Set-Content -Encoding UTF8 $TmpInfo

    (Get-Content -Raw (Join-Path $RootDir "build\windows\wails.exe.manifest.tmpl")) `
      -replace '__WIN_VERSION__', $WinVersion |
      Set-Content -Encoding UTF8 $TmpManifest

    & wails3 generate syso `
      -arch $Arch `
      -icon (Join-Path $RootDir "build\windows\icon.ico") `
      -manifest $TmpManifest `
      -info $TmpInfo `
      -out $SysoPath
    if ($LASTEXITCODE -ne 0) { throw "wails3 generate syso failed" }

    $env:GOOS = "windows"
    $env:GOARCH = $Arch
    $env:CGO_ENABLED = "0"
    if (Test-Path $ExePath) { Remove-Item -Force $ExePath }
    & go build -tags production -trimpath -buildvcs=false -ldflags "-w -s -H windowsgui -X main.version=$AppVersion" -o $ExePath .
    if ($LASTEXITCODE -ne 0) { throw "go build failed" }
  } finally {
    Remove-Item -Force -ErrorAction SilentlyContinue $SysoPath, $TmpInfo, $TmpManifest
  }

  $ZipPath = Join-Path $DistPath "ClipHub-${AppVersion}-windows-${Arch}-portable.zip"
  if (Test-Path $ZipPath) { Remove-Item -Force $ZipPath }
  Compress-Archive -Path $ExePath -DestinationPath $ZipPath -Force
  Write-Host "==> Created portable ZIP: $ZipPath"

  if (-not $SkipInstaller) {
    $Makensis = (Get-Command makensis -ErrorAction SilentlyContinue).Source
    if (-not $Makensis -and (Test-Path "C:\Program Files (x86)\NSIS\makensis.exe")) {
      $Makensis = "C:\Program Files (x86)\NSIS\makensis.exe"
    }
    if (-not $Makensis -and (Test-Path "C:\Program Files\NSIS\makensis.exe")) {
      $Makensis = "C:\Program Files\NSIS\makensis.exe"
    }
    if (-not $Makensis) {
      throw "makensis not found. Install NSIS or pass -SkipInstaller."
    }

    $SetupPath = Join-Path $DistPath "ClipHub-${AppVersion}-windows-${Arch}-setup.exe"
    if (Test-Path $SetupPath) { Remove-Item -Force $SetupPath }

    $NsiPath = Join-Path $RootDir "build\windows\nsis\installer.nsi"
    & $Makensis `
      /INPUTCHARSET UTF8 `
      "/DAPP_VERSION=$AppVersion" `
      "/DWIN_VERSION=$WinVersion" `
      "/DTARGET_ARCH=$Arch" `
      "/DBINARY_PATH=$ExePath" `
      "/DOUT_FILE=$SetupPath" `
      $NsiPath
    if ($LASTEXITCODE -ne 0) { throw "makensis failed" }
    Write-Host "==> Created NSIS installer: $SetupPath"
  }
} finally {
  Pop-Location
}
