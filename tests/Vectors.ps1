$ErrorActionPreference='Stop'
Push-Location (Split-Path $PSScriptRoot -Parent)
$exe=Join-Path $env:TEMP ("MoonlightVectors-"+[Guid]::NewGuid()+".exe")
try {
    & "$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /optimize+ "/out:$exe" Profile.cs Wire.cs tests\Vectors.cs
    if($LASTEXITCODE){ throw "vector build failed" }
    & $exe
    if($LASTEXITCODE){ throw "vector mismatch" }
} finally {
    if(Test-Path -LiteralPath $exe){Remove-Item -LiteralPath $exe}
    Pop-Location
}
