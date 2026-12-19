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

function Invoke-InnoProgram([string] $FilePath) {
    # Start-Process -Wait also waits for the application launched by Setup.
    # Only wait for the installer itself to exit.
    $process = Start-Process -FilePath $FilePath -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART' -PassThru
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

foreach ($path in @($appDir) + $shortcuts) {
    if (Test-Path -LiteralPath $path) { throw "Pre-existing installation or shortcut at $path" }
}
if (Get-DivineUninstallEntry) { throw 'Pre-existing Divine DPS uninstall entry in HKCU' }
$expectedHash = (Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash
Invoke-InnoProgram $setup

try {
    $window = Wait-InstallState 'the installed Divine DPS window to open automatically' {
        Get-Process -Name DivineDPS -ErrorAction SilentlyContinue |
            Where-Object { $_.Path -eq $app -and $_.MainWindowHandle -ne [IntPtr]::Zero -and $_.MainWindowTitle -eq 'Divine DPS' } |
            Select-Object -First 1
    }
    Write-Host "Found installed application window, PID $($window.Id)"
    # Keep a process handle so ExitCode remains available even if WM_CLOSE
    # finishes before WaitForExit starts.
    $null = $window.Handle
    if (-not $window.CloseMainWindow() -or -not $window.WaitForExit(15000) -or $window.ExitCode -ne 0) {
        throw "Failed to close installed application cleanly, PID $($window.Id)"
    }
    $window.Dispose()

    foreach ($path in @($app, $notices, $uninstaller) + $shortcuts) {
        if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "Missing installed file $path" }
    }
    if ((Get-FileHash -LiteralPath $app -Algorithm SHA256).Hash -ne $expectedHash) {
        throw 'Installed DivineDPS.exe differs from the release build'
    }
    $shell = New-Object -ComObject WScript.Shell
    foreach ($path in $shortcuts) {
        $target = $shell.CreateShortcut($path).TargetPath
        if ($target -ne $app) { throw "Unexpected target for $path -> $target" }
    }
    $entry = Get-DivineUninstallEntry
    if (-not $entry) { throw 'Missing per-user uninstall entry in HKCU' }
    Write-Host 'Verified the executable, third-party notices, both shortcuts and uninstall registration.'
}
finally {
    if (Test-Path -LiteralPath $uninstaller -PathType Leaf) {
        Invoke-InnoProgram $uninstaller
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
