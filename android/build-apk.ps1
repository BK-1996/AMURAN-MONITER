$ErrorActionPreference = 'Stop'
$androidDir = Split-Path -Parent $MyInvocation.MyCommand.Path
Write-Host '================================================================' -ForegroundColor Green
Write-Host '  AMURAN Monitor v3.1 - Android APK Build Helper (By BK)' -ForegroundColor Green
Write-Host '================================================================' -ForegroundColor Green

$sdkCandidates = @(@(
    $env:ANDROID_HOME,
    $env:ANDROID_SDK_ROOT,
    "$env:LOCALAPPDATA\Android\Sdk",
    'C:\Android\Sdk'
) | Where-Object { $_ -and (Test-Path $_) })

if (-not $sdkCandidates) {
    Write-Host 'Android SDK was not detected on this PC.' -ForegroundColor Yellow
    Write-Host 'Open folder "d:\Clone\AMURAN-Monitor\android" in Android Studio -> Build -> Build APK(s).' -ForegroundColor Cyan
    exit 1
}

$sdk = $sdkCandidates[0]
"sdk.dir=$($sdk -replace '\\', '\\')" | Set-Content -Path (Join-Path $androidDir 'local.properties') -Encoding ASCII
Write-Host "Using Android SDK: $sdk"

$gradlew = Join-Path $androidDir 'gradlew.bat'
if (Test-Path $gradlew) {
    & $gradlew -p $androidDir assembleDebug
    exit $LASTEXITCODE
}

$gradleCmd = Get-Command gradle -ErrorAction SilentlyContinue
if ($gradleCmd) {
    Push-Location $androidDir
    try {
        & gradle assembleDebug
        exit $LASTEXITCODE
    } finally {
        Pop-Location
    }
}

Write-Host 'No gradlew.bat or system gradle found. Open d:\Clone\AMURAN-Monitor\android in Android Studio -> Build -> Generate Signed / Debug APK.' -ForegroundColor Cyan
exit 2
