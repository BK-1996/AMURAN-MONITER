Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()

$uninstExe = $env:AMURAN_UNINSTALL_EXE
$instDir   = $env:AMURAN_INSTALL_DIR
$role      = $env:AMURAN_INSTALL_ROLE
$icoPath   = $env:AMURAN_ICON_PATH
$logoPath  = $env:AMURAN_LOGO_PATH

if (-not $role) { $role = "student" }

$cBg     = [System.Drawing.Color]::FromArgb(5, 8, 7)
$cPanel  = [System.Drawing.Color]::FromArgb(11, 17, 14)
$cPanel2 = [System.Drawing.Color]::FromArgb(16, 25, 21)
$cBorder = [System.Drawing.Color]::FromArgb(27, 43, 35)
$cAccent = [System.Drawing.Color]::FromArgb(16, 185, 129)
$cDanger = [System.Drawing.Color]::FromArgb(239, 68, 68)
$cText   = [System.Drawing.Color]::FromArgb(236, 253, 245)
$cMuted  = [System.Drawing.Color]::FromArgb(127, 159, 142)

$form = New-Object System.Windows.Forms.Form
$form.Text = "AMURAN Monitor v3.1 Uninstaller"
$form.Size = New-Object System.Drawing.Size(540, 410)
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.MinimizeBox = $false
$form.StartPosition = 'CenterScreen'
$form.BackColor = $cBg
$form.ForeColor = $cText

if ($icoPath -and (Test-Path $icoPath)) {
    try { $form.Icon = New-Object System.Drawing.Icon($icoPath) } catch {}
}

$titleFont = New-Object System.Drawing.Font("Segoe UI", 13, [System.Drawing.FontStyle]::Bold)
$regFont   = New-Object System.Drawing.Font("Segoe UI", 9.5)
$boldFont  = New-Object System.Drawing.Font("Segoe UI", 9.5, [System.Drawing.FontStyle]::Bold)

# Header
$hdr = New-Object System.Windows.Forms.Panel
$hdr.Dock = 'Top'
$hdr.Height = 76
$hdr.BackColor = $cPanel
$form.Controls.Add($hdr)

if ($logoPath -and (Test-Path $logoPath)) {
    $pic = New-Object System.Windows.Forms.PictureBox
    $pic.ImageLocation = $logoPath
    $pic.SizeMode = 'Zoom'
    $pic.Location = New-Object System.Drawing.Point(16, 14)
    $pic.Size = New-Object System.Drawing.Size(48, 48)
    $hdr.Controls.Add($pic)
}

$hTitle = New-Object System.Windows.Forms.Label
$hTitle.Text = "Uninstall AMURAN Monitor v3.1"
$hTitle.Font = $titleFont
$hTitle.ForeColor = $cText
$hTitle.Location = New-Object System.Drawing.Point(76, 14)
$hTitle.Size = New-Object System.Drawing.Size(440, 26)
$hdr.Controls.Add($hTitle)

$hSub = New-Object System.Windows.Forms.Label
$hSub.Text = "Installed Role: $($role.ToUpper())  |  Developed by BK"
$hSub.Font = $regFont
$hSub.ForeColor = $cAccent
$hSub.Location = New-Object System.Drawing.Point(76, 42)
$hSub.Size = New-Object System.Drawing.Size(440, 20)
$hdr.Controls.Add($hSub)

$hdrDiv = New-Object System.Windows.Forms.Panel
$hdrDiv.Dock = 'Bottom'
$hdrDiv.Height = 1
$hdrDiv.BackColor = $cBorder
$hdr.Controls.Add($hdrDiv)

# Footer
$footer = New-Object System.Windows.Forms.Panel
$footer.Dock = 'Bottom'
$footer.Height = 56
$footer.BackColor = $cPanel
$form.Controls.Add($footer)

$fDiv = New-Object System.Windows.Forms.Panel
$fDiv.Dock = 'Top'
$fDiv.Height = 1
$fDiv.BackColor = $cBorder
$footer.Controls.Add($fDiv)

$wm = New-Object System.Windows.Forms.Label
$wm.Text = "AMURAN Monitor v3.1 - By BK"
$wm.ForeColor = $cMuted
$wm.Font = New-Object System.Drawing.Font("Segoe UI", 8.5)
$wm.Location = New-Object System.Drawing.Point(14, 19)
$wm.Size = New-Object System.Drawing.Size(220, 18)
$footer.Controls.Add($wm)

$btnAction = New-Object System.Windows.Forms.Button
$btnAction.Text = "Uninstall"
$btnAction.FlatStyle = 'Flat'
$btnAction.BackColor = $cAccent
$btnAction.ForeColor = [System.Drawing.Color]::FromArgb(4, 18, 12)
$btnAction.Font = $boldFont
$btnAction.Location = New-Object System.Drawing.Point(322, 12)
$btnAction.Size = New-Object System.Drawing.Size(96, 31)
$footer.Controls.Add($btnAction)

$btnClose = New-Object System.Windows.Forms.Button
$btnClose.Text = "Cancel"
$btnClose.FlatStyle = 'Flat'
$btnClose.BackColor = $cPanel2
$btnClose.ForeColor = $cText
$btnClose.FlatAppearance.BorderColor = $cBorder
$btnClose.Font = $regFont
$btnClose.Location = New-Object System.Drawing.Point(426, 12)
$btnClose.Size = New-Object System.Drawing.Size(88, 31)
$footer.Controls.Add($btnClose)

# Body
$body = New-Object System.Windows.Forms.Panel
$body.Dock = 'Fill'
$body.BackColor = $cBg
$form.Controls.Add($body)
$body.BringToFront()

$lblDesc = New-Object System.Windows.Forms.Label
$lblDesc.Font = $regFont
$lblDesc.ForeColor = $cText
$lblDesc.Location = New-Object System.Drawing.Point(18, 18)
$lblDesc.Size = New-Object System.Drawing.Size(492, 86)
$guardNote = if ($role -eq "master" -or $role -eq "both") {
    "Role '$($role.ToUpper())' does not require Master password or approval to uninstall."
} else {
    "Student protection active: your PC or Android Master will receive an Approve/Deny prompt (or use Master Password if configured)."
}
$lblDesc.Text = "Installation folder:`n$instDir`n`n$guardNote`nClick Uninstall to completely remove files, shortcuts, and background services."
$body.Controls.Add($lblDesc)

$pb = New-Object System.Windows.Forms.ProgressBar
$pb.Location = New-Object System.Drawing.Point(18, 114)
$pb.Size = New-Object System.Drawing.Size(492, 18)
$pb.Minimum = 0
$pb.Maximum = 100
$pb.Value = 0
$body.Controls.Add($pb)

$logBox = New-Object System.Windows.Forms.TextBox
$logBox.Multiline = $true
$logBox.ReadOnly = $true
$logBox.ScrollBars = 'Vertical'
$logBox.BackColor = $cPanel2
$logBox.ForeColor = $cText
$logBox.BorderStyle = 'FixedSingle'
$logBox.Font = New-Object System.Drawing.Font("Consolas", 8.5)
$logBox.Location = New-Object System.Drawing.Point(18, 142)
$logBox.Size = New-Object System.Drawing.Size(492, 130)
$logBox.Text = "Ready to uninstall AMURAN Monitor v3.1."
$body.Controls.Add($logBox)

$script:done = $false

$btnClose.Add_Click({ $form.Close() })

$btnAction.Add_Click({
    if ($script:done) {
        $form.Close()
        return
    }
    $btnAction.Enabled = $false
    $btnClose.Enabled = $false
    $pb.Style = 'Marquee'
    $logBox.Text = "Initializing removal for AMURAN Monitor v3.1 ($role role)...`r`n"
    if ($role -ne "master" -and $role -ne "both") {
        $logBox.AppendText("Sending live permission request to connected PC / Android Master (wait up to 45s)...`r`n")
    }
    [System.Windows.Forms.Application]::DoEvents()

    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $uninstExe
    $psi.Arguments = "-no-confirm"
    $psi.WorkingDirectory = [System.IO.Path]::GetTempPath()
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true

    $p = [System.Diagnostics.Process]::Start($psi)
    while (-not $p.HasExited) {
        [System.Windows.Forms.Application]::DoEvents()
        Start-Sleep -Milliseconds 60
    }
    $out = ($p.StandardOutput.ReadToEnd() + $p.StandardError.ReadToEnd()).Trim()
    if ($out) { $logBox.AppendText("$out`r`n") }

    $pb.Style = 'Blocks'
    if ($p.ExitCode -eq 0) {
        $pb.Value = 100
        $lblDesc.Text = "AMURAN Monitor v3.1 has been cleanly uninstalled.`n`nAll services, startup registrations, and application files have been removed."
        $logBox.AppendText("Uninstall complete.`r`n")
        $script:done = $true
        $btnAction.Text = "Finish"
        $btnAction.Enabled = $true
    } else {
        $pb.Value = 0
        $hSub.Text = "Uninstall Blocked (Master Permission Required)"
        $hSub.ForeColor = $cDanger
        $lblDesc.Text = "Uninstall was refused. Check the log below (ensure PC or Android Master is online to tap Approve, or enter the Master Password if configured)."
        $btnClose.Text = "Close"
        $btnClose.Enabled = $true
        $btnAction.Text = "Retry"
        $btnAction.Enabled = $true
    }
})

[void]$form.ShowDialog()
