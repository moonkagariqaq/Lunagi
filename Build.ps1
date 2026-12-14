$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try {
    $csc="$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
    & $csc /nologo /optimize+ /platform:x64 /target:exe /out:Moonlight-I.exe /r:System.Xml.Linq.dll /r:System.Web.Extensions.dll Profile.cs Portal.cs Wire.cs Session.cs TrustPolicy.cs Program.cs
    if($LASTEXITCODE){throw 'Compile failed'}
} finally {Pop-Location}
