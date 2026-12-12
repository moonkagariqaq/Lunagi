param([string]$Go="go")
$ErrorActionPreference="Stop"
$root=(Resolve-Path "$PSScriptRoot\..\..").Path
$tmp=New-Item -ItemType Directory -Path (Join-Path $env:TEMP ("MoonTimer-"+[guid]::NewGuid()))
$rows=@()
foreach($variant in 'base','current'){
    $dir="$tmp\$variant"
    if($variant -eq 'base'){
        git -C $root archive --format=zip -o "$tmp\baseline.zip" 7949108:source/EsurfingGo
        if($LASTEXITCODE){throw "git archive"}
        Expand-Archive "$tmp\baseline.zip" $dir
    }else{
        Copy-Item "$root\source\EsurfingGo" $dir -Recurse
    }
    @"
package main
import ("testing";"time")
func BenchmarkWait(b *testing.B){
    c:=Client{states:NewStates(),wake:make(chan struct{},1)}
    b.ResetTimer()
    for i:=0;i<b.N;i++{ c.pause(2*time.Second) }
}
"@ | Set-Content "$dir\wait_test.go" -Encoding ascii
    Push-Location $dir
    try{
        $rows+=$variant
        $rows+=& $Go test -run '^$' -bench '^BenchmarkWait$' -benchtime=1x -count=3 -benchmem .
        if($LASTEXITCODE){throw "benchmark failed"}
    }finally{Pop-Location}
}
$rows | Set-Content "$PSScriptRoot\wait.txt" -Encoding ascii
