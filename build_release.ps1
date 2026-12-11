# Release build of the Go (Fyne) version of tbc-gui.
#
#   .\build_release.ps1                 # Windows exe + Android APK
#   .\build_release.ps1 -SkipAndroid    # Windows only
#
# Results go to release\:
#   tbc-gui-<version>-windows-amd64.zip   tbc-gui.exe (+ locales\ for editing translations)
#   tbc-gui-<version>-android-arm64.apk   signed APK
#
# The APK is signed with the key in $env:TBC_KEYSTORE (default
# %USERPROFILE%\.tbc-signing\tbc-release.jks); the password is taken from
# $env:TBC_KEYSTORE_PASS or keystore-password.txt next to the key. Keep the
# key: updates of an installed app must be signed with the same key.
param(
    [switch]$SkipAndroid,
    [switch]$SkipWindows,
    [string]$OutDir = "release"
)
$ErrorActionPreference = "Stop"
$root = $PSScriptRoot
Set-Location $root

$toml = Get-Content "cmd\tbc-gui\FyneApp.toml" -Raw
$version = [regex]::Match($toml, 'Version\s*=\s*"([^"]+)"').Groups[1].Value
$build = [regex]::Match($toml, 'Build\s*=\s*(\d+)').Groups[1].Value
Write-Host "tbc-gui $version (build $build)"

$out = Join-Path $root $OutDir
New-Item -ItemType Directory -Force $out | Out-Null

Write-Host "Tests..."
go vet ./internal/ui ./internal/single ./cmd/...
if ($LASTEXITCODE) { throw "go vet failed" }
go test ./internal/ui ./internal/single
if ($LASTEXITCODE) { throw "tests failed" }

if (-not $SkipWindows) {
    Write-Host "Windows..."
    $stage = Join-Path $out "windows"
    Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue
    New-Item -ItemType Directory -Force $stage | Out-Null
    # Same build as build_windows.ps1 (`fyne package --release` fails to
    # link with TDM-GCC here), with this release's version in the resources.
    $v = $version.Split(".") + @("0", "0")
    $syso = "cmd\tbc-gui\resource.syso"
    try {
        goversioninfo -64 -o $syso `
            -ver-major $v[0] -ver-minor $v[1] -ver-patch $v[2] -ver-build $build `
            -product-ver-major $v[0] -product-ver-minor $v[1] -product-ver-patch $v[2] -product-ver-build $build `
            -file-version "$version.$build" -product-version "$version.$build" `
            "build\windows\versioninfo-gui.json"
        if ($LASTEXITCODE) { throw "goversioninfo failed" }
        $env:CGO_ENABLED = "1"
        go build -trimpath -ldflags "-s -w -H windowsgui" -o (Join-Path $stage "tbc-gui.exe") .\cmd\tbc-gui
        if ($LASTEXITCODE) { throw "go build (windows) failed" }
    } finally {
        Remove-Item -Force $syso -ErrorAction SilentlyContinue
    }
    Copy-Item -Recurse "internal\ui\locales" (Join-Path $stage "locales")
    $zip = Join-Path $out "tbc-gui-$version-windows-amd64.zip"
    Remove-Item -Force $zip -ErrorAction SilentlyContinue
    Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip
    Remove-Item -Recurse -Force $stage
    Write-Host "  $zip"
}

if (-not $SkipAndroid) {
    Write-Host "Android..."
    if (-not $env:ANDROID_HOME) { $env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk" }
    if (-not $env:ANDROID_NDK_HOME) {
        $ndk = Get-ChildItem "$env:ANDROID_HOME\ndk" -Directory | Sort-Object Name | Select-Object -Last 1
        if (-not $ndk) { throw "Android NDK not found in $env:ANDROID_HOME\ndk" }
        $env:ANDROID_NDK_HOME = $ndk.FullName
    }
    $keystore = if ($env:TBC_KEYSTORE) { $env:TBC_KEYSTORE } else { "$env:USERPROFILE\.tbc-signing\tbc-release.jks" }
    if (-not (Test-Path $keystore)) { throw "Signing key not found: $keystore" }
    $pass = $env:TBC_KEYSTORE_PASS
    if (-not $pass) {
        $passFile = Join-Path (Split-Path $keystore) "keystore-password.txt"
        if (-not (Test-Path $passFile)) { throw "Set TBC_KEYSTORE_PASS or create $passFile" }
        $pass = (Get-Content $passFile -Raw).Trim()
    }
    # `fyne release` builds a non-debuggable APK but signs it only with the
    # v1 scheme (Android 11+ needs v2) and then stops for lack of bundletool
    # (needed only for an .aab). So its APK is aligned and signed again with
    # apksigner.
    Remove-Item -Force "cmd\tbc-gui\*.apk" -ErrorAction SilentlyContinue
    Push-Location "cmd\tbc-gui"
    try {
        fyne release --target android/arm64 --keystore $keystore --key-name tbc `
            --keystore-pass $pass --key-pass $pass 2>&1 | Out-Null
    } finally {
        Pop-Location
    }
    $apk = Get-ChildItem "cmd\tbc-gui\*.apk" -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $apk) { throw "fyne release (android) produced no APK" }
    $tools = Get-ChildItem "$env:ANDROID_HOME\build-tools" -Directory | Sort-Object { [version]$_.Name } | Select-Object -Last 1
    $aligned = Join-Path $out "aligned.apk"
    $dest = Join-Path $out "tbc-gui-$version-android-arm64.apk"
    & "$($tools.FullName)\zipalign.exe" -P 16 -f 4 $apk.FullName $aligned
    if ($LASTEXITCODE) { throw "zipalign failed" }
    $env:TBC_KS_PASS = $pass
    try {
        & "$($tools.FullName)\apksigner.bat" sign --ks $keystore --ks-key-alias tbc `
            --ks-pass env:TBC_KS_PASS --key-pass env:TBC_KS_PASS --out $dest $aligned
        if ($LASTEXITCODE) { throw "apksigner failed" }
    } finally {
        Remove-Item Env:TBC_KS_PASS -ErrorAction SilentlyContinue
        Remove-Item -Force $aligned, $apk.FullName, "$dest.idsig" -ErrorAction SilentlyContinue
    }
    & "$($tools.FullName)\apksigner.bat" verify $dest
    if ($LASTEXITCODE) { throw "APK signature check failed" }
    Write-Host "  $dest"
}

Get-ChildItem $out | Format-Table Name, @{n = "MB"; e = { [math]::Round($_.Length / 1MB, 1) } }
