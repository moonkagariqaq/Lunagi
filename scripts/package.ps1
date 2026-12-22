param([string]$Version = '4.0.0-beta.3')
$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^[0-9][a-zA-Z0-9.-]+$') { throw 'Invalid version' }
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $out = Join-Path 'artifacts' ([guid]::NewGuid().ToString())
    $stage = Join-Path $out 'dist'
    New-Item -ItemType Directory -Path $stage -Force | Out-Null
    Copy-Item build/Lunagi.exe,NOTICE.txt,PRIVACY.md,DISCLAIMER.md,licenses,docs/README.txt -Destination $stage -Recurse
    $zip = Join-Path $out "Lunagi-$Version-windows-x64.zip"
    Compress-Archive -Path "$stage/*" -DestinationPath $zip
    Get-FileHash -Path $zip,"$stage/Lunagi.exe" -Algorithm SHA256 | ForEach-Object {
        "$($_.Hash.ToLower())  $(Split-Path $_.Path -Leaf)"
    } | Set-Content "$out/SHA256SUMS.txt" -Encoding ascii
    Write-Output $out
} finally { Pop-Location }
