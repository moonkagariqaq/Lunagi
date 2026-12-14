$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
$src=Join-Path $root 'source'
$compiler=Join-Path $env:windir 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$exe=Join-Path ([IO.Path]::GetTempPath()) ('lunagi-host-creds-'+[guid]::NewGuid()+'.exe')
try {
    $sources=@('CampusLink.cs','Mobile.cs','V2.cs','Router.cs','Palette.cs') | ForEach-Object {Join-Path $src $_}
    & $compiler /nologo /codepage:65001 /target:exe /main:HostCredentialTests "/out:$exe" "/lib:$env:windir\Microsoft.NET\Framework64\v4.0.30319\WPF" /reference:WindowsBase.dll /reference:PresentationCore.dll /reference:PresentationFramework.dll /reference:System.Xaml.dll /reference:System.Web.dll /reference:System.Windows.Forms.dll /reference:System.Drawing.dll /reference:System.Web.Extensions.dll /reference:System.ServiceProcess.dll /reference:System.Security.dll $sources (Join-Path $PSScriptRoot 'HostCredentialTests.cs')
    if($LASTEXITCODE){throw 'Host credential test compile failed'}
    & $exe --windows-cleanup
    if($LASTEXITCODE){throw 'Host credential test failed'}
} finally {
    if(Test-Path -LiteralPath $exe){Remove-Item -LiteralPath $exe}
}
