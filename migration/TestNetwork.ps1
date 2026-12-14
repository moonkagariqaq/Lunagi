$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try {
    $exe=Join-Path $env:TEMP ("NetworkTests-"+[guid]::NewGuid()+".exe")
    & "$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /codepage:65001 /out:$exe /r:System.Web.dll /r:System.Web.Extensions.dll ..\TrustPolicy.cs HostLoop.cs NetworkPath.cs NetworkTests.cs
    if($LASTEXITCODE){throw "compile failed"}
    & $exe
    if($LASTEXITCODE){throw "network tests failed"}
}finally{Pop-Location}
