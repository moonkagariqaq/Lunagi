param([Parameter(Mandatory=$true)][string]$Phase5Repo,[string[]]$Cases=@('wan','freeze','hint','down','reject','cancel','external'))
$ErrorActionPreference='Stop'
$run=Join-Path $env:TEMP ('migration-'+[Guid]::NewGuid())
New-Item -ItemType Directory $run | Out-Null
$archive=Join-Path $run 'host.tar'
git -C $Phase5Repo archive --output=$archive 4c9f0b1c1ffcd030ab23cc4793093c4125eef1d3 source/CampusLink.cs source/V2.cs source/Router.cs source/Mobile.cs source/Palette.cs source/Lunagi.ico source/Mark.png source/lake.jpg source/forest.jpg source/beach.jpg
if($LASTEXITCODE){throw 'missing phase5 baseline'}
tar -xf $archive -C $run
if($LASTEXITCODE){throw 'extract'}
$overlay=Join-Path $PSScriptRoot 'trusted-origins-host.patch'
git -C $run apply --check $overlay
if($LASTEXITCODE){throw 'host overlay does not match reference'}
git -C $run apply $overlay
if($LASTEXITCODE){throw 'host overlay apply failed'}
$root=$run
$csc="$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
$mockExe="$run\mock.exe"
$harnessExe="$run\engine.exe"
$copy="$run\Isolated.cs"
$code=Get-Content "$run\source\CampusLink.cs" -Raw -Encoding UTF8
$code=$code.Replace('Adapter.Pick(s)','Migration.Pick(s)').Replace('s=s??Store.Read(machine);','if(s==null)throw new InvalidOperationException();')
if($code.Contains('Adapter.Pick(s)') -or $code.Contains('Store.Read(machine)')){throw 'fixture mismatch'}
Set-Content $copy $code -Encoding UTF8
& $csc /nologo /codepage:65001 /r:System.Web.Extensions.dll "/out:$mockExe" "$PSScriptRoot\HostLoop.cs" "$PSScriptRoot\Mock.cs"
if($LASTEXITCODE){throw 'mock compile'}
    & $csc /nologo /target:exe /codepage:65001 "/win32icon:$root\source\Lunagi.ico" "/resource:$root\source\Mark.png,Mark.png" "/lib:$env:windir\Microsoft.NET\Framework64\v4.0.30319\WPF" /reference:WindowsBase.dll /reference:PresentationCore.dll /reference:PresentationFramework.dll /reference:System.Xaml.dll /reference:System.Web.dll /main:Migration /optimize+ "/out:$harnessExe" "/resource:$mockExe,campus-core" "/resource:$root\source\lake.jpg,lake.jpg" "/resource:$root\source\forest.jpg,forest.jpg" "/resource:$root\source\beach.jpg,beach.jpg" /reference:System.Windows.Forms.dll /reference:System.Drawing.dll /reference:System.Web.Extensions.dll /reference:System.ServiceProcess.dll /reference:System.Security.dll $copy (Join-Path $root 'source\V2.cs') (Join-Path $root 'source\Router.cs') (Join-Path $root 'source\Mobile.cs') (Join-Path $root 'source\Palette.cs') (Join-Path $PSScriptRoot 'Harness.cs') (Join-Path $PSScriptRoot 'HostStart.cs')
if($LASTEXITCODE){throw 'host compile'}
Write-Host $run
foreach($mode in $Cases){
    & $harnessExe $mode
    if($LASTEXITCODE){throw $mode}
}
