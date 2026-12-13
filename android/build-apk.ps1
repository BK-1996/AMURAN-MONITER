$ErrorActionPreference = 'Stop'
$androidDir = Split-Path -Parent $MyInvocation.MyCommand.Path
Write-Host '================================================================' -ForegroundColor Green
Write-Host '  AMURAN Monitor v3.1 - Android Release APK Builder (By BK)' -ForegroundColor Green
Write-Host '================================================================' -ForegroundColor Green

$sdkCandidates = @(@(
    $env:ANDROID_HOME,
    $env:ANDROID_SDK_ROOT,
    "$env:LOCALAPPDATA\Android\Sdk",
    'C:\Android\Sdk'
) | Where-Object { $_ -and (Test-Path $_) })

if (-not $sdkCandidates -or $sdkCandidates.Count -eq 0) {
    Write-Host 'Android SDK was not detected on this PC.' -ForegroundColor Yellow
    exit 1
}

$sdk = $sdkCandidates[0]
"sdk.dir=$($sdk -replace '\\', '\\')" | Set-Content -Path (Join-Path $androidDir 'local.properties') -Encoding ASCII
Write-Host "Using Android SDK: $sdk"

# Ensure consistent release signing keystore exists (non-debuggable release APK)
$ksPath = Join-Path $androidDir 'amuran-release.jks'
if (-not (Test-Path $ksPath)) {
    $keytool = 'keytool'
    if ($env:JAVA_HOME -and (Test-Path "$env:JAVA_HOME\bin\keytool.exe")) {
        $keytool = "$env:JAVA_HOME\bin\keytool.exe"
    }
    Write-Host "Generating release signing keystore ($ksPath)..."
    & $keytool -genkeypair -v -keystore $ksPath -storepass 'amuranRelease2026' -keypass 'amuranRelease2026' `
        -alias 'amuranbk' -keyalg RSA -keysize 2048 -validity 10000 `
        -dname 'CN=BK, OU=AMURAN Monitor, O=AMURAN, C=IN'
    if ($LASTEXITCODE -ne 0) { throw 'keytool keystore generation failed' }
}

$gradlew = Join-Path $androidDir 'gradlew.bat'
if (Test-Path $gradlew) {
    & $gradlew -p $androidDir assembleRelease
    exit $LASTEXITCODE
}

$gradleCmd = Get-Command gradle -ErrorAction SilentlyContinue
if ($gradleCmd) {
    Push-Location $androidDir
    try {
        & gradle assembleRelease
        exit $LASTEXITCODE
    } finally {
        Pop-Location
    }
}

Write-Host 'No gradle found in PATH.' -ForegroundColor Red
exit 2
