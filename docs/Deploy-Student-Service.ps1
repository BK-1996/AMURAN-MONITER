<#
.SYNOPSIS
    Configures AMURAN Monitor Student Agent Windows Startup, Recovery, and Firewall rules.
    Acting Developer: BK | Guide/Scripts: Antigravity

.DESCRIPTION
    Creates a standard visible Windows Task Scheduler task (AMURANMonitorAgent) that starts
    amuran-agent.exe in background watchdog mode at logon with restart-on-failure recovery,
    and allows inbound connections on TCP 12100 + UDP 12101 for LAN/Tailscale discovery.

    Note on Windows "Reset this PC": Standard OS resets remove user-installed software.
    Re-run this provisioning script or include the package in your lab provisioning image
    to restore monitoring cleanly after an OS reset.
#>
param(
    [string]$InstallDir = (Split-Path -Parent (Split-Path -Parent $MyInvocation.MyCommand.Path)),
    [string]$OnboardingFile = "",
    [string]$ImportPassword = ""
)

$AgentExe = Join-Path $InstallDir "bin\amuran-agent.exe"
if (-not (Test-Path $AgentExe)) {
    $AltExe = Join-Path $InstallDir "amuran-agent.exe"
    if (Test-Path $AltExe) { $AgentExe = $AltExe }
    else { Write-Error "amuran-agent.exe not found under $InstallDir"; exit 1 }
}

if ($OnboardingFile -and (Test-Path $OnboardingFile)) {
    Write-Host "[*] Importing protected onboarding document..."
    $args = @("--import", $OnboardingFile, "--no-prompt")
    if ($ImportPassword) { $args += @("--password", $ImportPassword) }
    & $AgentExe @args
}

Write-Host "[*] Configuring Windows Firewall rules for AMURAN Student Agent (TCP 12100, UDP 12101)..."
New-NetFirewallRule -DisplayName "AMURAN Monitor Student (TCP 12100)" -Direction Inbound -Protocol TCP -LocalPort 12100 -Action Allow -Profile Domain,Private -ErrorAction SilentlyContinue | Out-Null
New-NetFirewallRule -DisplayName "AMURAN Monitor Discovery (UDP 12101)" -Direction Inbound -Protocol UDP -LocalPort 12101 -Action Allow -Profile Domain,Private -ErrorAction SilentlyContinue | Out-Null

Write-Host "[*] Registering Windows Task Scheduler ONLOGON recovery task (AMURANMonitorAgent)..."
$Action = New-ScheduledTaskAction -Execute $AgentExe -Argument "--watchdog --no-prompt"
$Trigger = New-ScheduledTaskTrigger -AtLogOn
$Settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) -MultipleInstances IgnoreNew
Register-ScheduledTask -TaskName "AMURANMonitorAgent" -Action $Action -Trigger $Trigger -Settings $Settings -Description "AMURAN Monitor Student Endpoint (Developed by BK)" -Force | Out-Null

Write-Host "[*] Launching background Student Agent now..."
& $AgentExe --background --no-prompt
Write-Host "[+] Deployment complete! AMURAN Student Agent is running in low-resource background mode."
