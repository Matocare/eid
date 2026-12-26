# Checks the built Windows program as a person uses it: install, start through the link, start by
# hand, uninstall. It also looks for readers with the smart-card service stopped and running.
#
# It is made for the build machine: it installs and removes the program for the current user, and it
# stops and starts the smart-card service, which needs an administrator.

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Set-Location (Join-Path $PSScriptRoot '..')

$built = Join-Path $PWD 'dist/matocare-eid-windows-amd64.exe'
$directory = Join-Path $env:LOCALAPPDATA 'Programs\MatoCare eID'
$program = Join-Path $directory 'matocare-eid.exe'
$data = Join-Path $env:LOCALAPPDATA 'MatoCare eID'
$link = 'HKCU:\Software\Classes\matocare-eid'
$listed = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\MatoCare eID'
$version = (Get-Content 'internal/version/VERSION').Trim()
$badLink = 'matocare-eid:read?h=dev&k=bad'
$pictures = Join-Path $PWD 'dist/pictures'
$faults = 0

function Check([string]$what, [bool]$good) {
    if ($good) { Write-Host "ok     $what" }
    else { Write-Host "FAULT  $what"; $script:faults++ }
}

function Start-Program([string]$file, [string]$arguments, [bool]$throughWindows = $false) {
    $start = [System.Diagnostics.ProcessStartInfo]::new($file)
    $start.Arguments = $arguments
    $start.UseShellExecute = $throughWindows
    return [System.Diagnostics.Process]::Start($start)
}

# The exit code, or "still open" after 20 seconds: a window that waits for a person does not end.
function Wait-Program($process) {
    if ($null -eq $process) { return 'not started' }
    if ($process.WaitForExit(20000)) { return $process.ExitCode }
    $process.Kill()
    return 'still open'
}

function Get-Text([string]$key, [string]$name) {
    if (-not (Test-Path $key)) { return $null }
    return (Get-Item $key).GetValue($name)
}

function Save-Picture([string]$name) {
    Add-Type -AssemblyName System.Windows.Forms, System.Drawing
    $area = [System.Windows.Forms.SystemInformation]::VirtualScreen
    $picture = [System.Drawing.Bitmap]::new($area.Width, $area.Height)
    $graphics = [System.Drawing.Graphics]::FromImage($picture)
    $graphics.CopyFromScreen($area.Location, [System.Drawing.Point]::Empty, $area.Size)
    New-Item -ItemType Directory -Force $pictures | Out-Null
    $picture.Save((Join-Path $pictures $name), [System.Drawing.Imaging.ImageFormat]::Png)
    $graphics.Dispose()
    $picture.Dispose()
}

# Waits for the window of a program and takes a picture of the screen.
function Test-Window($process, [string]$name) {
    for ($i = 0; $i -lt 40 -and -not $process.HasExited -and -not $process.MainWindowTitle; $i++) {
        Start-Sleep -Milliseconds 500
        $process.Refresh()
    }
    Start-Sleep -Seconds 2
    Check "$name`: a window with the name of the program" (-not $process.HasExited -and $process.MainWindowTitle -eq 'MatoCare eID')
    Save-Picture "windows-$name.png"
}

function Test-Readers([string]$when) {
    $output = go test -count=1 -v ./internal/pcsc 2>&1 | Out-String
    $good = $LASTEXITCODE -eq 0
    Write-Host $output
    Write-Host "       the service is now $((Get-Service SCardSvr).Status)"
    Check "$when`: no readers and no crash" ($good -and $output -match '\b0 readers')
}

Write-Host '--- Install'
Check 'nothing is installed before' (-not (Test-Path $directory) -and -not (Test-Path $link) -and -not (Test-Path $listed))
foreach ($time in 'first', 'second') {
    $code = Wait-Program (Start-Program $built '-install')
    Check "$time -install: exit code 0 (got $code)" ($code -eq 0)
    Check "$time -install: the program is at its place" ((Test-Path $program) -and (Get-FileHash $program).Hash -eq (Get-FileHash $built).Hash)
    Check "$time -install: no other file is there" (@(Get-ChildItem $directory -Force -ErrorAction SilentlyContinue).Count -eq 1)
}
Check 'the link is a link' ((Get-Text $link 'URL Protocol') -eq '' -and (Get-Text $link '') -eq 'URL:MatoCare eID')
$command = Get-Text "$link\shell\open\command" ''
Write-Host "       $command"
Check 'the command is quoted, with "%1"' ($command -eq "`"$program`" `"%1`"")
Check 'the list of installed apps has it' ((Get-Text $listed 'DisplayName') -eq 'MatoCare eID' -and (Get-Text $listed 'DisplayVersion') -eq $version -and (Get-Text $listed 'Publisher') -eq 'MatoCare')
Check 'the list of installed apps can remove it' ((Get-Text $listed 'UninstallString') -eq "`"$program`" -uninstall")

Write-Host '--- Start'
$code = Wait-Program (Start-Program $badLink '' $true)
Check "Windows opens a link with a bad key: it ends by itself, not with 0 (got $code)" ($code -is [int] -and $code -ne 0)
$code = Wait-Program (Start-Program $program "`"$badLink`"")
Check "the command with a bad key: it ends by itself, not with 0 (got $code)" ($code -is [int] -and $code -ne 0)
$code = Wait-Program (Start-Program $program "`"$badLink`" -uninstall")
Check "a link that adds an argument is refused (got $code)" ($code -is [int] -and $code -ne 0 -and (Test-Path $program) -and (Test-Path $link))

Write-Host '--- By hand'
$window = Start-Program $built ''
Test-Window $window 'installed'
$window.CloseMainWindow() | Out-Null
$code = Wait-Program $window
Check "the message closes, exit code 0 (got $code)" ($code -eq 0)
$window = Start-Program $program ''
Start-Sleep -Seconds 3
$code = Wait-Program (Start-Program $built '-install')
Check "-install over a program that is at work (got $code)" ($code -eq 0 -and (Test-Path $program) -and -not $window.HasExited)
$window.CloseMainWindow() | Out-Null
Wait-Program $window | Out-Null

Write-Host '--- The question'
# The helper needs the same Windows resources as the program.
Copy-Item 'cmd/matocare-eid/rsrc_windows_amd64.syso' 'scripts/question/'
go build -o "$env:RUNNER_TEMP/question.exe" ./scripts/question
$window = Start-Program "$env:RUNNER_TEMP/question.exe" ''
Test-Window $window 'question'
$code = Wait-Program $window
Check "the question closes by itself when the read ends, and that is a no (got $code)" ($code -eq 1)

Write-Host '--- Uninstall'
New-Item -ItemType Directory -Force $data | Out-Null
Set-Content (Join-Path $data 'allowed.json') '{}'
$code = Wait-Program (Start-Program $program '-uninstall')
Check "-uninstall: exit code 0 (got $code)" ($code -eq 0)
Check 'the link is gone' (-not (Test-Path $link))
Check 'the list of installed apps does not have it' (-not (Test-Path $listed))
Check 'the program and its directory are gone' (-not (Test-Path $directory))
Check 'the data directory is gone' (-not (Test-Path $data))
Write-Host "       in the directory for temporary files: $(@(Get-ChildItem $env:TEMP -Directory -Filter 'matocare-eid-*').Count) moved program(s)"

Write-Host '--- The smart-card service'
Get-Service SCardSvr | Format-List Status, StartType | Out-String | Write-Host
Stop-Service SCardSvr -Force
Test-Readers 'the service is stopped'
Set-Service SCardSvr -StartupType Manual
Start-Service SCardSvr
Check 'the service runs' ((Get-Service SCardSvr).Status -eq 'Running')
Test-Readers 'the service runs'
Start-Sleep -Seconds 10
Test-Readers 'the service runs for a while'
Write-Host '       What the tool of Windows itself says, to compare:'
$tool = Start-Process certutil -ArgumentList '-silent', '-scinfo' -PassThru -NoNewWindow -RedirectStandardOutput "$env:RUNNER_TEMP/scinfo.txt"
if (-not $tool.WaitForExit(20000)) { $tool.Kill() }
Get-Content "$env:RUNNER_TEMP/scinfo.txt" -TotalCount 8 | ForEach-Object { Write-Host "       $_" }

if ($faults -gt 0) { Write-Host "$faults fault(s)"; exit 1 }
Write-Host 'All checks passed.'
exit 0
