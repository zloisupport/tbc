# Builds tbc.exe (CLI) and/or tbc-gui.exe (GUI).
#   .\build_windows.ps1            # both
#   .\build_windows.ps1 -Target cli
#   .\build_windows.ps1 -Target gui
param(
    [ValidateSet("all", "cli", "gui")]
    [string]$Target = "all"
)

$ErrorActionPreference = "Stop"

function Build-Tbc {
    param(
        [string]$Name,
        [string]$Package,
        [string]$VersionInfo,
        [string]$LdFlags,
        [string]$CgoEnabled
    )

    $ResourceFile = Join-Path $Package "resource.syso"
    $OutputFile = ".\$Name.exe"
    $PreviousCgo = $env:CGO_ENABLED
    try {
        Write-Host "==> [$Name] Generating Windows resources..." -ForegroundColor Cyan
        goversioninfo -64 -o $ResourceFile $VersionInfo
        if (-not (Test-Path $ResourceFile)) {
            throw "resource.syso was not generated for $Name!"
        }

        Write-Host "==> [$Name] Building $OutputFile (CGO_ENABLED=$CgoEnabled)..." -ForegroundColor Cyan
        $env:CGO_ENABLED = $CgoEnabled
        go build -ldflags="$LdFlags" -o $OutputFile $Package
        if ($LASTEXITCODE -ne 0) {
            throw "Go build failed for $Name!"
        }
        Write-Host "==> [$Name] Output: $OutputFile" -ForegroundColor Green
    }
    finally {
        $env:CGO_ENABLED = $PreviousCgo
        if (Test-Path $ResourceFile) {
            Remove-Item $ResourceFile -Force
        }
    }
}

if ($Target -eq "all" -or $Target -eq "cli") {
    # The CLI does not link Fyne, so it needs no C compiler.
    Build-Tbc -Name "tbc" -Package ".\cmd\tbc" `
        -VersionInfo ".\build\windows\versioninfo.json" `
        -LdFlags "-s -w" -CgoEnabled "0"
}

if ($Target -eq "all" -or $Target -eq "gui") {
    # Fyne needs cgo (gcc in PATH). -H windowsgui hides the console window.
    Build-Tbc -Name "tbc-gui" -Package ".\cmd\tbc-gui" `
        -VersionInfo ".\build\windows\versioninfo-gui.json" `
        -LdFlags "-s -w -H windowsgui" -CgoEnabled "1"
}

Write-Host "Build completed successfully!" -ForegroundColor Green
