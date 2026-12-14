$ErrorActionPreference='Stop'
Push-Location "$PSScriptRoot\.."
try {
    & "$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe" /nologo /codepage:65001 /optimize+ /platform:x64 /target:exe /out:MigrationAdapter.exe /r:System.Web.dll /r:System.Xml.Linq.dll /r:System.Web.Extensions.dll /r:Microsoft.CSharp.dll Profile.cs Portal.cs Wire.cs Session.cs TrustPolicy.cs migration\HostLoop.cs migration\HostSession.cs migration\NetworkPath.cs
    if($LASTEXITCODE){throw 'Adapter compile failed'}
}finally{Pop-Location}
