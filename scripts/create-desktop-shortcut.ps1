# Creates a Windows desktop shortcut that opens TransferMatcher.
param(
    [Parameter(Mandatory = $true)]
    [string]$ExePath
)

$resolved = Resolve-Path -LiteralPath $ExePath
$exe = $resolved.Path
$desktop = [Environment]::GetFolderPath("Desktop")
$lnk = Join-Path $desktop "TransferMatcher.lnk"

$shell = New-Object -ComObject WScript.Shell
$shortcut = $shell.CreateShortcut($lnk)
$shortcut.TargetPath = $exe
$shortcut.WorkingDirectory = Split-Path -Parent $exe
$shortcut.IconLocation = "$exe,0"
$shortcut.Description = "TransferMatcher"
$shortcut.Save()

Write-Host "Desktop shortcut created: $lnk"
