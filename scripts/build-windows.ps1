param([ValidateSet("amd64", "arm64")][string]$Arch = "amd64")
$ErrorActionPreference = "Stop"
Push-Location (Join-Path $PSScriptRoot "..")
$OldCGO = $env:CGO_ENABLED
$OldOS = $env:GOOS
$OldArch = $env:GOARCH
try {
    $Version = if ($env:VERSION) { $env:VERSION } else { "1.0.0" }
    $Target = "dist/LocalFly-$Version-windows-$Arch"
    New-Item -ItemType Directory -Force $Target | Out-Null
    & go mod download all
    if ($LASTEXITCODE -ne 0) { throw "Dependency download failed" }
    & go run scripts/notices.go "$Target/THIRD_PARTY_NOTICES.txt"
    if ($LASTEXITCODE -ne 0) { throw "License generation failed" }
    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = $Arch
    & go build -trimpath '-ldflags=-s -w' -o "$Target/localfly.exe" .
    if ($LASTEXITCODE -ne 0) { throw "Build failed" }
    Copy-Item LICENSE, README.md -Destination $Target
    # Run the packaging helper for the build host, including when cross-compiling.
    $env:GOOS = $OldOS
    $env:GOARCH = $OldArch
    & go run scripts/verify-binary.go "$Target/localfly.exe" windows $Arch
    if ($LASTEXITCODE -ne 0) { throw "Binary architecture verification failed" }
    & go run scripts/archive.go $Target
    if ($LASTEXITCODE -ne 0) { throw "Packaging failed" }
    Write-Output "Ready: $Target.zip"
} finally {
    $env:CGO_ENABLED = $OldCGO
    $env:GOOS = $OldOS
    $env:GOARCH = $OldArch
    Pop-Location
}
