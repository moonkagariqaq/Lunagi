param([int]$Minutes=1440,[string]$Cases="",[switch]$Baseline,[string]$Output="$PSScriptRoot\..\..\..\..\outputs\Moonlight-IV")
$ErrorActionPreference='Stop'
if($Minutes -lt 1){throw 'Invalid duration'}
$root=(Resolve-Path "$PSScriptRoot\..\..").Path
$run=(New-Item -ItemType Directory -Path (Join-Path $Output (Get-Date -Format 'yyyyMMdd-HHmmss-fff')) -Force).FullName
$csc="$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
$mockExe="$run\mock.exe"
$harnessExe="$run\endurance.exe"
$copy="$run\Isolated.cs"
$code=Get-Content "$root\source\CampusLink.cs" -Raw -Encoding UTF8
$code=$code.Replace('Adapter.Pick(s)','Endurance.Pick(s)').Replace('s=s??Store.Read(machine);','if(s==null)throw new InvalidOperationException();')
if(($code.Split('Endurance.Pick').Length -ne 4) -or $code.Contains('Store.Read(machine)')){throw 'Check isolation points'}
if($Baseline){
    $code=(git -C $root show 11190ee:source/CampusLink.cs) -join [Environment]::NewLine
    $code=$code.Replace('Adapter.Pick(s)','Endurance.Pick(s)').Replace('s=s??Store.Read(machine);','if(s==null)throw new InvalidOperationException();')
}
if($code.Contains('Adapter.Pick(s)') -or !$code.Contains('p.Start();ChildJob')){throw 'fixture mismatch'}
$code=$code.Replace('p.Start();ChildJob','p.Start();Endurance.Trace("start",p.Id);ChildJob').Replace('attempt=revision;s=', 'attempt=revision;Endurance.Trace("attempt",attempt);s=').Replace('if(!desired||quit||attempt!=revision)continue;', 'if(!desired||quit||attempt!=revision){Endurance.Trace("stale",attempt);continue;}').Replace('process!=p||attempt!=revision)return;', 'process!=p||attempt!=revision){Endurance.Trace("discard",attempt);return;}')
$code=$code.Replace('if(p!=null)p.Dispose();','if(p!=null){p.Dispose();Endurance.Trace("processDisposed",attempt);}').Replace('if(writer!=null)writer.Dispose();','if(writer!=null){writer.Dispose();Endurance.Trace("stdinClosed",attempt);}').Replace('if(attempt!=revision||quit)continue;', 'if(attempt!=revision||quit){Endurance.Trace("stale",attempt);continue;}')
$code=$code.Replace('discarded++;continue;', 'discarded++;Endurance.Trace("stale",attempt);continue;')
Set-Content $copy $code -Encoding UTF8
& $csc /nologo "/out:$mockExe" "$PSScriptRoot\Mock.cs"
if($LASTEXITCODE){throw 'Mock compile'}
    $flag=if($Baseline){"/define:BASE"}else{"/define:PHASE4"}
    & $csc $flag /nologo /target:exe /codepage:65001 "/win32icon:$root\source\Lunagi.ico" "/resource:$root\source\Mark.png,Mark.png" "/lib:$env:windir\Microsoft.NET\Framework64\v4.0.30319\WPF" /reference:WindowsBase.dll /reference:PresentationCore.dll /reference:PresentationFramework.dll /reference:System.Xaml.dll /reference:System.Web.dll /main:Endurance /optimize+ "/out:$harnessExe" "/resource:$mockExe,campus-core" "/resource:$root\source\lake.jpg,lake.jpg" "/resource:$root\source\forest.jpg,forest.jpg" "/resource:$root\source\beach.jpg,beach.jpg" /reference:System.Windows.Forms.dll /reference:System.Drawing.dll /reference:System.Web.Extensions.dll /reference:System.ServiceProcess.dll /reference:System.Security.dll $copy (Join-Path $root 'source\V2.cs') (Join-Path $root 'source\Router.cs') (Join-Path $root 'source\Mobile.cs') (Join-Path $root 'source\Palette.cs') (Join-Path $PSScriptRoot 'Run.cs')
if($LASTEXITCODE){throw 'Harness compile'}
if($Cases -and $Cases -notmatch '^[a-z,-]+$'){throw 'case names'}
"$Minutes $Cases baseline=$Baseline" | Set-Content "$run/config.txt"
$p=Start-Process -FilePath $harnessExe -ArgumentList @('"' + $run + '" '+$Minutes+' '+$Cases) -WorkingDirectory $run -WindowStyle Hidden -PassThru -RedirectStandardError "$run\stderr.txt" -RedirectStandardOutput "$run\stdout.txt"
$p.Id | Set-Content "$run\pid.txt"
$run
