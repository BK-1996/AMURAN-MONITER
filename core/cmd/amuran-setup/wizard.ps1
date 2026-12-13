Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()

$defaultDir = $env:AMURAN_DEFAULT_DIR
$setupExe   = $env:AMURAN_SETUP_EXE
$iconPath   = $env:AMURAN_ICON_PATH
$logoPath   = $env:AMURAN_LOGO_PATH

$form = New-Object System.Windows.Forms.Form
$form.Text = "AMURAN Monitor v3.1 Setup Wizard"
$form.Size = New-Object System.Drawing.Size(540, 415)
$form.StartPosition = 'CenterScreen'
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.MinimizeBox = $true
$form.BackColor = [System.Drawing.Color]::FromArgb(245, 247, 246)
if ($iconPath -and (Test-Path $iconPath)) {
    try { $form.Icon = New-Object System.Drawing.Icon($iconPath) } catch {}
}

function Set-NoMnemonic($ctrl) {
    if ($ctrl.PSObject.Properties.Match('UseMnemonic').Count -gt 0) {
        $ctrl.UseMnemonic = $false
    }
}

$boldFont  = New-Object System.Drawing.Font("Segoe UI", 13, [System.Drawing.FontStyle]::Bold)
$subFont   = New-Object System.Drawing.Font("Segoe UI", 9.5, [System.Drawing.FontStyle]::Bold)
$regFont   = New-Object System.Drawing.Font("Segoe UI", 9)
$monoFont  = New-Object System.Drawing.Font("Consolas", 8.5)
$emerald   = [System.Drawing.Color]::FromArgb(16, 185, 129)
$darkBrand = [System.Drawing.Color]::FromArgb(7, 17, 13)

$bottomPanel = New-Object System.Windows.Forms.Panel
$bottomPanel.Dock = 'Bottom'
$bottomPanel.Height = 52
$bottomPanel.BackColor = [System.Drawing.Color]::FromArgb(236, 240, 238)
$form.Controls.Add($bottomPanel)

$btnCancel = New-Object System.Windows.Forms.Button
$btnCancel.Text = "Cancel"
$btnCancel.Size = New-Object System.Drawing.Size(84, 28)
$btnCancel.Location = New-Object System.Drawing.Point(432, 12)
$btnCancel.Add_Click({ $form.Close() })
$bottomPanel.Controls.Add($btnCancel)

$btnNext = New-Object System.Windows.Forms.Button
$btnNext.Text = "Next >"
$btnNext.Size = New-Object System.Drawing.Size(88, 28)
$btnNext.Location = New-Object System.Drawing.Point(336, 12)
$bottomPanel.Controls.Add($btnNext)
$form.AcceptButton = $btnNext
$form.CancelButton = $btnCancel

$btnBack = New-Object System.Windows.Forms.Button
$btnBack.Text = "< Back"
$btnBack.Size = New-Object System.Drawing.Size(84, 28)
$btnBack.Location = New-Object System.Drawing.Point(246, 12)
$bottomPanel.Controls.Add($btnBack)

$wmLbl = New-Object System.Windows.Forms.Label
$wmLbl.Text = "AMURAN Monitor v3.1 - Developer: BK"
$wmLbl.Font = New-Object System.Drawing.Font("Segoe UI", 8)
$wmLbl.ForeColor = [System.Drawing.Color]::DimGray
$wmLbl.Location = New-Object System.Drawing.Point(14, 18)
$wmLbl.Size = New-Object System.Drawing.Size(220, 20)
$bottomPanel.Controls.Add($wmLbl)

$contentHost = New-Object System.Windows.Forms.Panel
$contentHost.Dock = 'Fill'
$form.Controls.Add($contentHost)
$contentHost.BringToFront()

function Add-TopBanner($page, $title, $subtitle) {
    $hdr = New-Object System.Windows.Forms.Panel
    $hdr.Dock = 'Top'
    $hdr.Height = 62
    $hdr.BackColor = [System.Drawing.Color]::White
    $t = New-Object System.Windows.Forms.Label
    $t.Text = $title
    $t.UseMnemonic = $false
    $t.Font = $subFont
    $t.Location = New-Object System.Drawing.Point(18, 10)
    $t.Size = New-Object System.Drawing.Size(435, 20)
    $hdr.Controls.Add($t)
    $s = New-Object System.Windows.Forms.Label
    $s.Text = $subtitle
    $s.UseMnemonic = $false
    $s.Font = $regFont
    $s.ForeColor = [System.Drawing.Color]::DimGray
    $s.Location = New-Object System.Drawing.Point(26, 31)
    $s.Size = New-Object System.Drawing.Size(435, 26)
    $hdr.Controls.Add($s)
    if ($logoPath -and (Test-Path $logoPath)) {
        $pic = New-Object System.Windows.Forms.PictureBox
        $pic.ImageLocation = $logoPath
        $pic.SizeMode = 'Zoom'
        $pic.Size = New-Object System.Drawing.Size(44, 44)
        $pic.Location = New-Object System.Drawing.Point(466, 9)
        $hdr.Controls.Add($pic)
    }
    $sep = New-Object System.Windows.Forms.Panel
    $sep.Dock = 'Bottom'
    $sep.Height = 1
    $sep.BackColor = [System.Drawing.Color]::LightGray
    $hdr.Controls.Add($sep)
    $page.Controls.Add($hdr)
}

# PAGE 0: WELCOME
$p0 = New-Object System.Windows.Forms.Panel
$p0.Dock = 'Fill'
$p0.BackColor = [System.Drawing.Color]::White
$leftBanner = New-Object System.Windows.Forms.Panel
$leftBanner.Dock = 'Left'
$leftBanner.Width = 172
$leftBanner.BackColor = $darkBrand
if ($logoPath -and (Test-Path $logoPath)) {
    $wpic = New-Object System.Windows.Forms.PictureBox
    $wpic.ImageLocation = $logoPath
    $wpic.SizeMode = 'Zoom'
    $wpic.Size = New-Object System.Drawing.Size(96, 96)
    $wpic.Location = New-Object System.Drawing.Point(38, 36)
    $leftBanner.Controls.Add($wpic)
}
$wBrand = New-Object System.Windows.Forms.Label
$wBrand.Text = "AMURAN MONITOR`nClassroom & E2EE`nManagement Suite"
$wBrand.UseMnemonic = $false
$wBrand.ForeColor = $emerald
$wBrand.Font = New-Object System.Drawing.Font("Segoe UI", 9.5, [System.Drawing.FontStyle]::Bold)
$wBrand.TextAlign = 'TopCenter'
$wBrand.Location = New-Object System.Drawing.Point(10, 148)
$wBrand.Size = New-Object System.Drawing.Size(152, 70)
$leftBanner.Controls.Add($wBrand)
$p0.Controls.Add($leftBanner)

$wTitle = New-Object System.Windows.Forms.Label
$wTitle.Text = "Welcome to the AMURAN Monitor`nSetup Wizard"
$wTitle.Font = $boldFont
$wTitle.Location = New-Object System.Drawing.Point(192, 26)
$wTitle.Size = New-Object System.Drawing.Size(316, 54)
$p0.Controls.Add($wTitle)

$wDesc = New-Object System.Windows.Forms.Label
$wDesc.Font = $regFont
$wDesc.Text = "This wizard will install AMURAN Monitor v3.1 tailored to the exact role of this PC:`n`n  - Student PC: Lightweight background endpoint (Import Key only)`n  - Master PC: Streamlined Monitoring Console + AMURAN Configurator`n  - Both: Dual-Role Master with Parent Master privacy toggles`n`nProtected by 4096-bit RSA, ECDH P-256, AES-256-GCM & .amuranauth isolation.`nTo continue, click Next."
$wDesc.Location = New-Object System.Drawing.Point(192, 92)
$wDesc.Size = New-Object System.Drawing.Size(318, 210)
$p0.Controls.Add($wDesc)
$contentHost.Controls.Add($p0)

# PAGE 1: ROLE SELECTION
$p1 = New-Object System.Windows.Forms.Panel
$p1.Dock = 'Fill'
$p1.Visible = $false
Add-TopBanner $p1 "Select PC Installation Role" "Choose how this PC will be used on your LAN or remote network."

$rbStudent = New-Object System.Windows.Forms.RadioButton
$rbStudent.Text = "Student PC (Monitored Endpoint Only)"
$rbStudent.Font = $subFont
$rbStudent.Location = New-Object System.Drawing.Point(24, 78)
$rbStudent.Size = New-Object System.Drawing.Size(470, 22)
$p1.Controls.Add($rbStudent)
$lblS = New-Object System.Windows.Forms.Label
$lblS.Text = "Installs ONLY the low-RAM background Student Agent and Key Import tool.`nNo Master Console, no Configurator, and students cannot alter monitoring settings."
$lblS.Font = $regFont; $lblS.ForeColor = [System.Drawing.Color]::DimGray
$lblS.Location = New-Object System.Drawing.Point(44, 100); $lblS.Size = New-Object System.Drawing.Size(460, 34)
$p1.Controls.Add($lblS)

$rbMaster = New-Object System.Windows.Forms.RadioButton
$rbMaster.Text = "Master PC (Teacher / Admin Console + AMURAN Configurator)"
$rbMaster.Font = $subFont
$rbMaster.Location = New-Object System.Drawing.Point(24, 146)
$rbMaster.Size = New-Object System.Drawing.Size(470, 22)
$p1.Controls.Add($rbMaster)
$lblM = New-Object System.Windows.Forms.Label
$lblM.Text = "Installs Monitoring & Control Console + separate AMURAN Configurator`nfor key generation, .amuranauth/.veyonauth creation, Tailscale/Cloudflare & defaults."
$lblM.UseMnemonic = $false
$lblM.Font = $regFont; $lblM.ForeColor = [System.Drawing.Color]::DimGray
$lblM.Location = New-Object System.Drawing.Point(44, 168); $lblM.Size = New-Object System.Drawing.Size(465, 36)
$p1.Controls.Add($lblM)

$rbBoth = New-Object System.Windows.Forms.RadioButton
$rbBoth.Text = "Both (Master Console + Monitored Student Mode)"
$rbBoth.Font = $subFont
$rbBoth.Location = New-Object System.Drawing.Point(24, 214)
$rbBoth.Size = New-Object System.Drawing.Size(470, 22)
$p1.Controls.Add($rbBoth)
$lblB = New-Object System.Windows.Forms.Label
$lblB.Text = "Installs Master Console, AMURAN Configurator, AND Student Endpoint so this`nMaster can also connect under a Parent Master with privacy & control toggles."
$lblB.UseMnemonic = $false
$lblB.Font = $regFont; $lblB.ForeColor = [System.Drawing.Color]::DimGray
$lblB.Location = New-Object System.Drawing.Point(44, 236); $lblB.Size = New-Object System.Drawing.Size(460, 34)
$p1.Controls.Add($lblB)

if ($env:AMURAN_DEFAULT_ROLE -eq "student") { $rbStudent.Checked = $true }
elseif ($env:AMURAN_DEFAULT_ROLE -eq "both") { $rbBoth.Checked = $true }
else { $rbMaster.Checked = $true }
$contentHost.Controls.Add($p1)

# PAGE 2: DESTINATION & OPTIONS
$p2 = New-Object System.Windows.Forms.Panel
$p2.Dock = 'Fill'
$p2.Visible = $false
Add-TopBanner $p2 "Choose Install Location & Options" "Select destination folder and startup shortcuts."

$dirLbl = New-Object System.Windows.Forms.Label
$dirLbl.Text = "Destination Folder:"
$dirLbl.Font = $subFont
$dirLbl.Location = New-Object System.Drawing.Point(24, 84)
$dirLbl.Size = New-Object System.Drawing.Size(300, 20)
$p2.Controls.Add($dirLbl)

$tbDir = New-Object System.Windows.Forms.TextBox
$tbDir.Text = $defaultDir
$tbDir.Font = $regFont
$tbDir.Location = New-Object System.Drawing.Point(24, 108)
$tbDir.Size = New-Object System.Drawing.Size(392, 24)
$p2.Controls.Add($tbDir)

$btnBrowse = New-Object System.Windows.Forms.Button
$btnBrowse.Text = "Browse..."
$btnBrowse.Location = New-Object System.Drawing.Point(424, 107)
$btnBrowse.Size = New-Object System.Drawing.Size(80, 25)
$btnBrowse.Add_Click({
    $fbd = New-Object System.Windows.Forms.FolderBrowserDialog
    $fbd.SelectedPath = $tbDir.Text
    if ($fbd.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { $tbDir.Text = $fbd.SelectedPath }
})
$p2.Controls.Add($btnBrowse)

$chkShortcuts = New-Object System.Windows.Forms.CheckBox
$chkShortcuts.Text = "Create Desktop & Start Menu shortcuts (with AMURAN icon)"
$chkShortcuts.UseMnemonic = $false
$chkShortcuts.Font = $regFont
$chkShortcuts.Checked = $true
$chkShortcuts.Location = New-Object System.Drawing.Point(24, 156)
$chkShortcuts.Size = New-Object System.Drawing.Size(460, 24)
$p2.Controls.Add($chkShortcuts)

$chkStartAgent = New-Object System.Windows.Forms.CheckBox
$chkStartAgent.Text = "Start background Student Agent immediately after install (Student / Both role)"
$chkStartAgent.Font = $regFont
$chkStartAgent.Checked = $true
$chkStartAgent.Location = New-Object System.Drawing.Point(24, 188)
$chkStartAgent.Size = New-Object System.Drawing.Size(470, 24)
$p2.Controls.Add($chkStartAgent)
$contentHost.Controls.Add($p2)

# PAGE 3: INSTALL PROGRESS
$p3 = New-Object System.Windows.Forms.Panel
$p3.Dock = 'Fill'
$p3.Visible = $false
Add-TopBanner $p3 "Installing AMURAN Monitor" "Please wait while AMURAN Monitor is configured for your selected role..."

$pb = New-Object System.Windows.Forms.ProgressBar
$pb.Location = New-Object System.Drawing.Point(24, 82)
$pb.Size = New-Object System.Drawing.Size(480, 20)
$pb.Style = 'Marquee'
$p3.Controls.Add($pb)

$logBox = New-Object System.Windows.Forms.TextBox
$logBox.Multiline = $true
$logBox.ReadOnly = $true
$logBox.ScrollBars = 'Vertical'
$logBox.Font = $monoFont
$logBox.BackColor = [System.Drawing.Color]::FromArgb(12, 18, 15)
$logBox.ForeColor = [System.Drawing.Color]::FromArgb(209, 250, 229)
$logBox.Location = New-Object System.Drawing.Point(24, 114)
$logBox.Size = New-Object System.Drawing.Size(480, 198)
$p3.Controls.Add($logBox)
$contentHost.Controls.Add($p3)

# PAGE 4: FINISH
$p4 = New-Object System.Windows.Forms.Panel
$p4.Dock = 'Fill'
$p4.BackColor = [System.Drawing.Color]::White
$p4.Visible = $false
$fBanner = New-Object System.Windows.Forms.Panel
$fBanner.Dock = 'Left'; $fBanner.Width = 172; $fBanner.BackColor = $darkBrand
if ($logoPath -and (Test-Path $logoPath)) {
    $fpic = New-Object System.Windows.Forms.PictureBox
    $fpic.ImageLocation = $logoPath; $fpic.SizeMode = 'Zoom'
    $fpic.Size = New-Object System.Drawing.Size(96, 96)
    $fpic.Location = New-Object System.Drawing.Point(38, 36)
    $fBanner.Controls.Add($fpic)
}
$p4.Controls.Add($fBanner)

$fTitle = New-Object System.Windows.Forms.Label
$fTitle.Text = "Completing the AMURAN Monitor`nSetup Wizard"
$fTitle.Font = $boldFont
$fTitle.Location = New-Object System.Drawing.Point(192, 28)
$fTitle.Size = New-Object System.Drawing.Size(316, 54)
$p4.Controls.Add($fTitle)

$fDesc = New-Object System.Windows.Forms.Label
$fDesc.Font = $regFont
$fDesc.Location = New-Object System.Drawing.Point(192, 94)
$fDesc.Size = New-Object System.Drawing.Size(318, 110)
$p4.Controls.Add($fDesc)

$chkLaunch = New-Object System.Windows.Forms.CheckBox
$chkLaunch.Text = "Launch AMURAN Monitor now"
$chkLaunch.Font = $regFont
$chkLaunch.Checked = $true
$chkLaunch.Location = New-Object System.Drawing.Point(192, 220)
$chkLaunch.Size = New-Object System.Drawing.Size(280, 24)
$p4.Controls.Add($chkLaunch)
$contentHost.Controls.Add($p4)

$script:step = 0
$pages = @($p0, $p1, $p2, $p3, $p4)
function Get-SelectedRole {
    if ($rbStudent.Checked) { return "student" }
    if ($rbBoth.Checked) { return "both" }
    return "master"
}

function Show-Step($idx) {
    $script:step = $idx
    for ($i = 0; $i -lt $pages.Count; $i++) { $pages[$i].Visible = ($i -eq $idx) }
    $role = Get-SelectedRole
    $chkStartAgent.Enabled = ($role -ne "master")
    $btnBack.Enabled = ($idx -eq 1 -or $idx -eq 2)
    $btnCancel.Enabled = ($idx -lt 3)
    if ($idx -eq 2) { $btnNext.Text = "Install" }
    elseif ($idx -eq 4) { $btnNext.Text = "Finish"; $btnNext.Enabled = $true; $btnCancel.Enabled = $false }
    else { $btnNext.Text = "Next >"; $btnNext.Enabled = ($idx -ne 3) }
}

$btnBack.Add_Click({
    if ($script:step -gt 0 -and $script:step -lt 3) { Show-Step ($script:step - 1) }
})

$btnNext.Add_Click({
    $role = Get-SelectedRole
    $dest = $tbDir.Text.Trim()
    if ($script:step -eq 0 -or $script:step -eq 1) {
        Show-Step ($script:step + 1)
        return
    }
    if ($script:step -eq 2) {
        if (-not $dest) { [System.Windows.Forms.MessageBox]::Show("Please select an installation folder.", "AMURAN Setup") | Out-Null; return }
        Show-Step 3
        $btnNext.Enabled = $false; $btnBack.Enabled = $false
        $logBox.Text = "Installing AMURAN Monitor ($role role) into $dest...`r`n"
        [System.Windows.Forms.Application]::DoEvents()

        $psi = New-Object System.Diagnostics.ProcessStartInfo
        $psi.FileName = $setupExe
        $argStr = "-dir `"$dest`" -role $role -quiet"
        if (-not $chkShortcuts.Checked) { $argStr += " -no-shortcut" }
        $psi.Arguments = $argStr
        $psi.UseShellExecute = $false
        $psi.CreateNoWindow = $true
        $psi.RedirectStandardOutput = $true
        $psi.RedirectStandardError = $true
        $p = [System.Diagnostics.Process]::Start($psi)
        while (-not $p.HasExited) {
            [System.Windows.Forms.Application]::DoEvents()
            Start-Sleep -Milliseconds 60
        }
        $outTxt = ($p.StandardOutput.ReadToEnd() + $p.StandardError.ReadToEnd()) -replace "(?<!`r)`n", "`r`n"
        $logBox.AppendText($outTxt)
        if ($p.ExitCode -ne 0) {
            $pb.Style = 'Blocks'; $pb.Value = 0
            [System.Windows.Forms.MessageBox]::Show("Installation failed. Check the log.", "AMURAN Setup") | Out-Null
            $btnCancel.Enabled = $true
            return
        }
        if ($role -ne "master" -and $chkStartAgent.Checked) {
            $agentExe = Join-Path $dest "bin\amuran-agent.exe"
            if (Test-Path $agentExe) {
                $ap = New-Object System.Diagnostics.ProcessStartInfo
                $ap.FileName = $agentExe
                $ap.Arguments = "--background --resume --no-prompt --role $role"
                $ap.UseShellExecute = $false
                $ap.CreateNoWindow = $true
                [void][System.Diagnostics.Process]::Start($ap)
                $logBox.AppendText("Started background Student Agent ($role role).`r`n")
            }
        }
        $pb.Style = 'Blocks'; $pb.Value = 100
        if ($role -eq "student") {
            $chkLaunch.Text = "Open Key Import window now (no Desktop shortcut added)"
        } else {
            $chkLaunch.Text = "Launch AMURAN Monitor now"
        }
        $fDesc.Text = "AMURAN Monitor v3.1 has been installed to:`n$dest`n`nInstalled Role: $($role.ToUpper())`nClick Finish to close Setup."
        Show-Step 4
        return
    }
    if ($script:step -eq 4) {
        if ($chkLaunch.Checked) {
            $exe = Join-Path $dest "AMURAN-Monitor.exe"
            if (Test-Path $exe) { Start-Process -FilePath $exe -WorkingDirectory $dest }
        }
        $form.Close()
    }
})

Show-Step 0
$form.Add_Shown({ $form.Activate() })
[void]$form.ShowDialog()
