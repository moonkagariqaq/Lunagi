$ErrorActionPreference='Stop'
$exe=Join-Path $env:TEMP ('lunagi-host-start-'+[Guid]::NewGuid()+'.exe')
Push-Location $PSScriptRoot
try {
    & "$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /codepage:65001 /target:exe "/out:$exe" /r:System.Web.dll /r:System.Web.Extensions.dll HostStartTests.cs HostStart.cs HostLoop.cs NetworkPath.cs ..\TrustPolicy.cs
    if($LASTEXITCODE){throw 'Host-start regression compile failed'}
    & $exe
    if($LASTEXITCODE){throw 'Host-start regression failed'}
} finally {
    Pop-Location
    if(Test-Path $exe){Remove-Item $exe}
}
