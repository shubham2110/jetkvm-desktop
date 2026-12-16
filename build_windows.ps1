# Builds the Windows x64 client with the bundled OpenH264 library.
# Requires Go and an x64 MinGW-w64 C/C++ toolchain on PATH.
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'
$go = Get-Command go.exe -CommandType Application -ErrorAction Stop
$buildEnvironment = @{
    GOOS = 'windows'
    GOARCH = 'amd64'
    CGO_ENABLED = '1'
}
$previousEnvironment = @{}
Push-Location -LiteralPath $PSScriptRoot
try {
    foreach ($name in $buildEnvironment.Keys) {
        $previousEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
        [Environment]::SetEnvironmentVariable($name, $buildEnvironment[$name], 'Process')
    }

    $outputDir = New-Item -ItemType Directory -Path 'dist' -Force
    $executable = Join-Path $outputDir.FullName 'jetkvm-desktop.exe'
    & $go.Source build -trimpath -ldflags '-s -w -extldflags=-static' -o $executable ./cmd/jetkvm-desktop
    if ($LASTEXITCODE -ne 0) {
        throw "Windows build failed (go build exit code $LASTEXITCODE). See the compiler output above."
    }
    Write-Output "Built $executable"
}
finally {
    foreach ($name in $previousEnvironment.Keys) {
        [Environment]::SetEnvironmentVariable($name, $previousEnvironment[$name], 'Process')
    }
    Pop-Location
}
