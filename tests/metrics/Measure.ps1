param([int]$Rounds=6,[string]$Baseline='7949108')
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot\..\..").Path
$bin=New-Item -ItemType Directory -Path (Join-Path $env:TEMP ("Moonlight-"+[guid]::NewGuid()))
$dummy="$bin\fixture.dat"
$f=[IO.File]::Create($dummy)
try{$f.SetLength(10084864)}finally{$f.Dispose()}
git -C $root archive --format=zip "-o" "$bin\base.zip" $Baseline source
if($LASTEXITCODE){throw "baseline missing"}
Expand-Archive "$bin\base.zip" "$bin\base"
$csc="$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
foreach($label in 'base','current'){
    $src=if($label -eq 'base'){"$bin\base\source"}else{"$root\source"}
    $optimization=if($label -eq 'base'){'/optimize-'}else{'/optimize+'}
    & $csc $optimization /nologo /codepage:65001 /main:MainWindow "/out:$bin\$label.exe" "/lib:$env:windir\Microsoft.NET\Framework64\v4.0.30319\WPF" /reference:WindowsBase.dll,PresentationCore.dll,PresentationFramework.dll,System.Xaml.dll,System.Web.dll,System.Windows.Forms.dll,System.Drawing.dll,System.Web.Extensions.dll,System.ServiceProcess.dll,System.Security.dll "/resource:$dummy,campus-core" "/resource:$src\Mark.png,Mark.png" "/resource:$src\lake.jpg,lake.jpg" "/resource:$src\forest.jpg,forest.jpg" "/resource:$src\beach.jpg,beach.jpg" "$src\CampusLink.cs" "$src\Mobile.cs" "$src\Palette.cs" "$src\V2.cs" "$src\Router.cs" "$PSScriptRoot\Bench.cs"
    if($LASTEXITCODE){throw "compile failed"}
}
$rows=@("Round,Variant,Case,FixtureBytes,FirstMs,RepeatMs,PrivateBytes,PeakWorkingSetBytes,CpuMs")
for($i=1;$i -le $Rounds;$i++){
    $order=if($i%2){'base','current'}else{'current','base'}
    foreach($label in $order){
        $exe="$bin\$label.exe"
        foreach($case in 'core','ui'){
            $folder="$bin\$label-$i"
            $result=& $exe $case $folder
            if($LASTEXITCODE){throw "benchmark failed"}
            $rows+="$i,$label,$case,$((Get-Item $exe).Length),$result"
            if($case -eq 'core'){Remove-Item -LiteralPath "$folder\campus-core.exe"}
        }
    }
}
$rows | Set-Content "$PSScriptRoot\results.csv" -Encoding ascii
