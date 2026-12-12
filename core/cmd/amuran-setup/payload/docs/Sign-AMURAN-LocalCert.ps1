# Run as Administrator in a trusted lab/classroom to self-sign AMURAN Monitor
# executables with a local Authenticode certificate so Windows SmartScreen &
# Defender recognize your organization's local publisher identity ("BK").
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)
$cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject "CN=BK - AMURAN Monitor Local Publisher" -CertStoreLocation "Cert:\LocalMachine\My" -NotAfter (Get-Date).AddYears(3)

# Trust the cert locally (Root + TrustedPublisher) on this lab machine
$storeRoot = New-Object System.Security.Cryptography.X509Certificates.X509Store("Root", "LocalMachine")
$storeRoot.Open("ReadWrite"); $storeRoot.Add($cert); $storeRoot.Close()
$storePub = New-Object System.Security.Cryptography.X509Certificates.X509Store("TrustedPublisher", "LocalMachine")
$storePub.Open("ReadWrite"); $storePub.Add($cert); $storePub.Close()

Get-ChildItem -Path $root -Recurse -Filter "*.exe" | ForEach-Object {
    Write-Host "Signing $($_.FullName)..."
    Set-AuthenticodeSignature -FilePath $_.FullName -Certificate $cert | Out-Null
}
Write-Host "Done! All AMURAN Monitor binaries signed with local publisher cert."
