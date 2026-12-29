# Reproducible Windows amd64 release build script for ScnuJw Desktop.
# Produces:
#   - build\ScnuJw-windows-amd64\        (openable runnable folder: scnujw.exe + Sqlitecore.dll)
#   - build\ScnuJw-windows-amd64.zip     (standard Windows Explorer compatible ZIP, Optimal compression)
#   - build\scnujw-setup-<ver>-amd64.exe (solid-LZMA NSIS installer, unless -SkipInstaller is passed)

[CmdletBinding()]
param(
    [switch]$SkipInstaller,
    [string]$Version = "",
    [double]$MaxSizeMB = 0
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$DesktopDir = Split-Path -Parent $PSScriptRoot
$MygoConfigPath = Join-Path $DesktopDir 'mygo.json'
if (-not (Test-Path -LiteralPath $MygoConfigPath)) {
    throw "mygo.json not found at $MygoConfigPath"
}

$Config = Get-Content -LiteralPath $MygoConfigPath -Raw -Encoding UTF8 | ConvertFrom-Json
$Slug = if ($Config.PSObject.Properties['slug'] -and $Config.slug) { [string]$Config.slug } else { 'scnujw' }
$OutRel = if ($Config.PSObject.Properties['out'] -and $Config.out) { [string]$Config.out } else { 'build' }
$AppVersion = if ($Version) { $Version.TrimStart('v') } elseif ($Config.PSObject.Properties['version'] -and $Config.version) { [string]$Config.version } else { '1.0.0' }

$BuildRoot = Join-Path $DesktopDir $OutRel
$MygoTargetDir = Join-Path $BuildRoot 'windows-amd64'
$StageName = 'ScnuJw-windows-amd64'
$StageDir = Join-Path $BuildRoot $StageName
$ZipPath = Join-Path $BuildRoot ($StageName + '.zip')
$StaleDevExe = Join-Path $DesktopDir 'desktop.exe'
$StaleBuildExe = Join-Path $BuildRoot ($Slug + '.exe')

Write-Host "[1/5] Cleaning previous build outputs..."
if (-not (Test-Path -LiteralPath $BuildRoot)) {
    New-Item -ItemType Directory -Path $BuildRoot -Force | Out-Null
}
foreach ($path in @($StageDir, $ZipPath, $MygoTargetDir, $StaleDevExe, $StaleBuildExe)) {
    if (Test-Path -LiteralPath $path) {
        Remove-Item -LiteralPath $path -Recurse -Force
    }
}
Get-ChildItem -LiteralPath $BuildRoot -Filter ($Slug + '-setup-*.exe') -ErrorAction SilentlyContinue | ForEach-Object {
    Remove-Item -LiteralPath $_.FullName -Force
}

Write-Host "[2/5] Building production binary with go tool mygo build..."
$MygoArgs = @('tool', 'mygo', 'build', '-platform', 'windows/amd64')
if ($SkipInstaller) {
    $MygoArgs += '-skip-installer'
}
if ($Version) {
    $MygoArgs += @('-version', $AppVersion)
}
if ($MaxSizeMB -gt 0) {
    $MygoArgs += @('-max-size', ([string]$MaxSizeMB))
}

Push-Location $DesktopDir
try {
    & go @MygoArgs
    if ($LASTEXITCODE -ne 0) {
        throw "go tool mygo build failed with exit code $LASTEXITCODE"
    }
} finally {
    Pop-Location
}

if (-not (Test-Path -LiteralPath $MygoTargetDir)) {
    throw "Expected mygo output directory not found: $MygoTargetDir"
}

$BuiltExe = Join-Path $MygoTargetDir ($Slug + '.exe')
$BuiltSqlite = Join-Path $MygoTargetDir 'Sqlitecore.dll'
if (-not (Test-Path -LiteralPath $BuiltExe)) {
    throw "Production executable missing: $BuiltExe"
}
if (-not (Test-Path -LiteralPath $BuiltSqlite)) {
    throw "Required runtime library missing: $BuiltSqlite"
}

Write-Host "[3/5] Staging runnable folder $StageDir..."
New-Item -ItemType Directory -Path $StageDir -Force | Out-Null

$InstallerPath = $null
$ExpectedExeName = $Slug + '.exe'
Get-ChildItem -LiteralPath $MygoTargetDir -Force | ForEach-Object {
    $name = $_.Name
    if ($name -like ($Slug + '-setup-*.exe')) {
        $destInstaller = Join-Path $BuildRoot $name
        Move-Item -LiteralPath $_.FullName -Destination $destInstaller -Force
        $InstallerPath = $destInstaller
        return
    }
    if ($name -eq '.mygo-files' -or $name -eq 'mygo-files.txt' -or $name -like '*.zip' -or $name -like '*.tar.gz') {
        return
    }
    $destName = if ($name -ieq $ExpectedExeName) { $ExpectedExeName } else { $name }
    Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $StageDir $destName) -Recurse -Force
}

Remove-Item -LiteralPath $MygoTargetDir -Recurse -Force

$StagedExe = Join-Path $StageDir ($Slug + '.exe')
$StagedSqlite = Join-Path $StageDir 'Sqlitecore.dll'
if (-not (Test-Path -LiteralPath $StagedExe) -or -not (Test-Path -LiteralPath $StagedSqlite)) {
    throw "Staging verification failed: missing scnujw.exe or Sqlitecore.dll in $StageDir"
}

Write-Host "[4/5] Creating compressed ZIP archive $ZipPath..."
Add-Type -AssemblyName 'System.IO.Compression.FileSystem'
[System.IO.Compression.ZipFile]::CreateFromDirectory(
    $StageDir,
    $ZipPath,
    [System.IO.Compression.CompressionLevel]::Optimal,
    $true
)

Write-Host "[5/5] Build complete. Artifact sizes:"
$ExeInfo = Get-Item -LiteralPath $StagedExe
$DllInfo = Get-Item -LiteralPath $StagedSqlite
$ZipInfo = Get-Item -LiteralPath $ZipPath
$FolderBytes = (Get-ChildItem -LiteralPath $StageDir -Recurse -File | Measure-Object -Property Length -Sum).Sum

Write-Host ("  Folder     : {0}" -f $StageDir)
Write-Host ("  scnujw.exe : {0,12:N0} B ({1:N2} MiB)" -f $ExeInfo.Length, ($ExeInfo.Length / 1MB))
Write-Host ("  Sqlitecore : {0,12:N0} B ({1:N2} MiB)" -f $DllInfo.Length, ($DllInfo.Length / 1MB))
Write-Host ("  Folder Sum : {0,12:N0} B ({1:N2} MiB)" -f $FolderBytes, ($FolderBytes / 1MB))
Write-Host ("  ZIP Archive: {0,12:N0} B ({1:N2} MiB) -> {2}" -f $ZipInfo.Length, ($ZipInfo.Length / 1MB), $ZipPath)
if ($InstallerPath -and (Test-Path -LiteralPath $InstallerPath)) {
    $SetupInfo = Get-Item -LiteralPath $InstallerPath
    Write-Host ("  NSIS Setup : {0,12:N0} B ({1:N2} MiB) -> {2}" -f $SetupInfo.Length, ($SetupInfo.Length / 1MB), $InstallerPath)
}
