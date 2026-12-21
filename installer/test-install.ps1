$ErrorActionPreference = 'Stop'
if (-not $IsWindows -or $env:GITHUB_ACTIONS -ne 'true') {
    throw 'This installation test runs only on a disposable Windows GitHub Actions runner.'
}

$dist = Join-Path (Split-Path -Parent $PSScriptRoot) 'dist'
$setup = Join-Path $dist 'DivineDPS-Setup.exe'
$source = Join-Path $dist 'DivineDPS.exe'
$appDir = Join-Path $env:LOCALAPPDATA 'Programs\Divine DPS'
$app = Join-Path $appDir 'DivineDPS.exe'
$notices = Join-Path $appDir 'THIRD_PARTY_NOTICES.txt'
$uninstaller = Join-Path $appDir 'unins000.exe'
$shortcuts = @(
    Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'Divine DPS.lnk'
    Join-Path ([Environment]::GetFolderPath('Programs')) 'Divine DPS.lnk'
)

# WM_CLOSE now keeps the listener in the tray. Exercise the same explicit
# exit command used by the application's tray menu.
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class DivineWindow {
    [DllImport("user32.dll", EntryPoint="PostMessageW")]
    public static extern bool PostMessage(IntPtr h, uint msg, IntPtr wp, IntPtr lp);
}
'@
function Stop-DivineWindow($Window) {
    $null = $Window.Handle
    if (-not [DivineWindow]::PostMessage($Window.MainWindowHandle, 0x8005, [IntPtr]::Zero, [IntPtr]::Zero) -or
        -not $Window.WaitForExit(15000) -or $Window.ExitCode -ne 0) {
        throw 'Failed to exit Divine DPS'
    }
}

function Invoke-InnoProgram([string] $FilePath) {
    # Start-Process -Wait also waits for the application launched by Setup.
    # Only wait for the installer itself to exit.
    $options = @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART')
    $process = Start-Process -FilePath $FilePath -ArgumentList $options -PassThru -Environment @{
        APPDATA = $profileDir.FullName
        DIVINEDPS_NO_UPDATE = '1'
    }
    if (-not $process.WaitForExit(60000)) {
        throw "Timed out waiting for $FilePath"
    }
    if ($process.ExitCode -ne 0) {
        throw "$FilePath exited with code $($process.ExitCode)"
    }
}

function Wait-InstallState([string] $Description, [scriptblock] $Probe) {
    $clock = [Diagnostics.Stopwatch]::StartNew()
    do {
        $result = & $Probe
        if ($result) { return $result }
        Start-Sleep -Milliseconds 250
    } while ($clock.Elapsed.TotalSeconds -lt 30)
    throw "Timed out waiting for $Description"
}

function Get-DivineUninstallEntry {
    $roots = @(
        'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*'
        'HKCU:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'
    )
    Get-ItemProperty -Path $roots -ErrorAction SilentlyContinue |
        Where-Object { $_.DisplayName -like 'Divine DPS*' -and $_.UninstallString -match [regex]::Escape($uninstaller) } |
        Select-Object -First 1
}

function Get-InstalledDivineProcess {
    Get-Process -Name DivineDPS -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $app }
}

function Assert-DivineInstallation {
    foreach ($path in @($app, $notices, $uninstaller) + $shortcuts) {
        if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "Missing installed file $path" }
    }
    if ((Get-FileHash -LiteralPath $app -Algorithm SHA256).Hash -ne $expectedHash) {
        throw 'Installed DivineDPS.exe differs from the release build'
    }
    if ((Get-FileHash -LiteralPath $notices -Algorithm SHA256).Hash -ne $expectedNoticesHash) {
        throw 'Installed third-party notices differ from the release build'
    }
    $shell = New-Object -ComObject WScript.Shell
    foreach ($path in $shortcuts) {
        $target = $shell.CreateShortcut($path).TargetPath
        if ($target -ne $app) { throw "Unexpected target for $path -> $target" }
    }
    $entry = Get-DivineUninstallEntry
    if (-not $entry) { throw 'Missing per-user uninstall entry in HKCU' }
    Write-Host 'Verified the executable, third-party notices, both shortcuts and uninstall registration.'
    return $entry
}

foreach ($path in @($appDir) + $shortcuts) {
    if (Test-Path -LiteralPath $path) { throw "Pre-existing installation or shortcut at $path" }
}
if (Get-DivineUninstallEntry) { throw 'Pre-existing Divine DPS uninstall entry in HKCU' }
$expectedHash = (Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash
$sourceNotices = Join-Path (Split-Path -Parent $PSScriptRoot) 'THIRD_PARTY_NOTICES.txt'
$expectedNoticesHash = (Get-FileHash -LiteralPath $sourceNotices -Algorithm SHA256).Hash
$profileDir = [IO.Directory]::CreateTempSubdirectory('DivineDPS-')
try {
    Invoke-InnoProgram $setup
    $window = Wait-InstallState 'the installed Divine DPS window to open automatically' {
        Get-InstalledDivineProcess |
            Where-Object { $_.MainWindowHandle -ne [IntPtr]::Zero -and $_.MainWindowTitle -eq 'Divine DPS' } |
            Select-Object -First 1
    }
    Write-Host "Found installed application window, PID $($window.Id)"
    Stop-DivineWindow $window
    $window.Dispose()
    $null = Assert-DivineInstallation

    # Give Setup different files to replace, so a no-op would fail the hash checks.
    $settingsDir = Join-Path $profileDir.FullName 'DivineDPS'
    $null = [IO.Directory]::CreateDirectory($settingsDir)
    $threshold = Join-Path $settingsDir 'threshold.txt'
    [IO.File]::WriteAllText($threshold, '740')
    [IO.File]::WriteAllText($app, 'Previous executable')
    [IO.File]::WriteAllText($notices, 'Previous notices')
    # Launch the exact same installer as the desktop updater, with an
    # ephemeral CI-only signing key and no access to the release key.
    $process = Start-Process -FilePath 'go.exe' -ArgumentList 'test -count=1 -v -timeout 120s -run ^TestVerifiedSetup$ .' -PassThru -NoNewWindow -Environment @{
        APPDATA = $profileDir.FullName
        DIVINEDPS_NO_UPDATE = '1'
        POECHECK_SETUP_TEST = '1'
    }
    if (-not $process.WaitForExit(150000) -or $process.ExitCode -ne 0) {
        throw 'Verified installer launch failed'
    }
    $entry = Assert-DivineInstallation
    for ($i = 0; $i -lt 8; $i++) {
        if (Get-InstalledDivineProcess) { throw 'Silent update unexpectedly restarted Divine DPS' }
        Start-Sleep -Milliseconds 250
    }
    if ([IO.File]::ReadAllText($threshold) -cne '740') { throw 'Silent update changed the DPS threshold' }
    Write-Host 'Verified silent update replaced installed files, preserved the threshold and left Divine DPS closed.'
    $restart = Start-Process -FilePath $setup -ArgumentList '/VERYSILENT /SUPPRESSMSGBOXES /NORESTART /DIVINEUPDATE=1 /DIVINERESTART=open' -PassThru -Environment @{
        APPDATA = $profileDir.FullName
        DIVINEDPS_NO_UPDATE = '1'
    }
    if (-not $restart.WaitForExit(60000) -or $restart.ExitCode -ne 0) { throw 'Restart update failed' }
    $reopened = Wait-InstallState 'app to restart after requested update' {
        Get-InstalledDivineProcess | Where-Object { $_.MainWindowTitle -eq 'Divine DPS' } | Select-Object -First 1
    }
    Stop-DivineWindow $reopened
    Write-Host 'Verified explicit update restart.'
}
finally {
    try {
        foreach ($process in Get-InstalledDivineProcess) {
            Stop-DivineWindow $process
        }
        if (Test-Path -LiteralPath $uninstaller -PathType Leaf) {
            Invoke-InnoProgram $uninstaller
        }
    }
    finally {
        $profileDir.Delete($true)
    }
}

$remainingPaths = @($app, $notices, $uninstaller, $entry.PSPath) + $shortcuts
$null = Wait-InstallState 'removal of files, shortcuts and HKCU registration' {
    foreach ($path in $remainingPaths) {
        if (Test-Path -LiteralPath $path) { return $false }
    }
    return $true
}
Write-Host 'Divine DPS uninstalled successfully.'
