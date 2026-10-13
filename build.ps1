# Build Video To Frame untuk Windows: exe + installer.
#
#   .\build.ps1                          # versi default, ffmpeg dari C:\ffmpeg\bin
#   .\build.ps1 -Version 1.2.0 -FfmpegDir D:\tools\ffmpeg\bin
#   .\build.ps1 -SkipInstaller           # hanya dist\app (portable)
#
# Hasil:
#   dist\app\VideoToFrame.exe + dist\app\ffmpeg\   (versi portable, bisa di-zip)
#   dist\VideoToFrame-Setup-<versi>.exe            (installer)

param(
    [string]$Version = "1.0.0",
    [string]$FfmpegDir = "C:\ffmpeg\bin",
    [switch]$SkipInstaller
)

$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$app = "dist\app"
if (Test-Path $app) { Remove-Item -Recurse -Force $app }
New-Item -ItemType Directory -Force "$app\ffmpeg" | Out-Null

Write-Host "==> Resource Windows (ikon, versi, manifest)"
go run github.com/tc-hib/go-winres@v0.3.3 simply `
    --icon cmd\videotoframe\icon.png --manifest gui `
    --product-name "Video To Frame" --file-description "Video To Frame" `
    --product-version $Version --file-version $Version `
    --original-filename VideoToFrame.exe `
    --arch amd64 --out cmd\videotoframe\rsrc
if ($LASTEXITCODE) { throw "go-winres gagal" }

Write-Host "==> go build"
$env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$Version" -o "$app\VideoToFrame.exe" .\cmd\videotoframe
if ($LASTEXITCODE) { throw "go build gagal" }

Write-Host "==> Salin ffmpeg dari $FfmpegDir"
foreach ($f in @("ffmpeg.exe", "ffprobe.exe")) {
    if (-not (Test-Path "$FfmpegDir\$f")) { throw "$f tidak ada di $FfmpegDir" }
    Copy-Item "$FfmpegDir\$f" "$app\ffmpeg\"
}
# build ffmpeg "shared" butuh DLL-nya; build "static" tidak punya DLL
Get-ChildItem "$FfmpegDir\*.dll" -ErrorAction SilentlyContinue | Copy-Item -Destination "$app\ffmpeg\"

if ($SkipInstaller) { Write-Host "Selesai: $app"; exit 0 }

Write-Host "==> Installer (Inno Setup)"
$iscc = @(
    "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe",
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "$env:ProgramFiles\Inno Setup 6\ISCC.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) { throw "Inno Setup 6 tidak ditemukan. Install: winget install JRSoftware.InnoSetup" }

& $iscc /Q "/DAppVersion=$Version" installer\VideoToFrame.iss
if ($LASTEXITCODE) { throw "ISCC gagal" }
Write-Host "Selesai: dist\VideoToFrame-Setup-$Version.exe"
