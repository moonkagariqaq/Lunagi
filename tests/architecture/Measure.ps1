param([string]$Go="go",[int]$Rounds=8)
$ErrorActionPreference = "Stop"
$csc = "$env:windir\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
$bin = New-Item -ItemType Directory -Force -Path "$PSScriptRoot/bin"
Push-Location $bin.FullName
try {
    & $Go build -trimpath -o check.exe "$PSScriptRoot/check.go"
    if ($LASTEXITCODE) { throw "Go build failed" }
    & $csc /nologo /platform:x64 /optimize+ /out:local.exe "$PSScriptRoot\Host.cs"
    if ($LASTEXITCODE) { throw "C# local build failed" }
    & $csc /nologo /platform:x64 /optimize+ /define:HYBRID /out:hybrid.exe "$PSScriptRoot\Host.cs"
    if ($LASTEXITCODE) { throw "C# hybrid build failed" }

    function Measure-HostRun([string]$mode, [int]$round) {
        $size = (Get-Item "$mode.exe").Length
        $info = New-Object Diagnostics.ProcessStartInfo
        $info.FileName = "$($bin.FullName)\$mode.exe"
        $info.WorkingDirectory = $bin.FullName
        $info.UseShellExecute = $false
        $info.RedirectStandardInput = $true
        $info.RedirectStandardOutput = $true
        $clock = [Diagnostics.Stopwatch]::StartNew()
        $client = [Diagnostics.Process]::Start($info)
        $group = @($client)
        try {
            $ready = $client.StandardOutput.ReadLine()
            $startup = $clock.Elapsed.TotalMilliseconds
            if ($null -eq $ready) { throw "Startup failed" }
            if ($mode -eq "hybrid") {
                $group += [Diagnostics.Process]::GetProcessById([int]$ready)
                $size += (Get-Item check.exe).Length
            }
            function Get-CpuTimeMs {
                $total = 0
                foreach ($proc in $group) {
                    $proc.Refresh()
                    $total += $proc.TotalProcessorTime.TotalMilliseconds
                }
                return $total
            }
            $initial = Get-CpuTimeMs
            Start-Sleep -Milliseconds 1000
            $before = Get-CpuTimeMs
            $privateBytes = ($group | Measure-Object PrivateMemorySize64 -Sum).Sum
            $workingSet = ($group | Measure-Object WorkingSet64 -Sum).Sum
            $clock.Restart()
            $client.StandardInput.WriteLine("start")
            $count = $client.StandardOutput.ReadLine()
            $burst = $clock.Elapsed.TotalMilliseconds
            $after = Get-CpuTimeMs
            if ($count -ne "2500") { throw "Invalid count" }
            $client.StandardInput.Close()
            $client.WaitForExit()
            if ($client.ExitCode) { throw "Child failed" }
            [pscustomobject]@{
                round=$round; mode=$mode; startup_ms=$startup; private_bytes=$privateBytes
                working_set=$workingSet; idle_cpu_ms=$before-$initial
                burst_ms=$burst; burst_cpu_ms=$after-$before; exe_bytes=$size
            }
        } finally {
            if (!$client.HasExited) { $client.StandardInput.Close() }
            foreach ($proc in $group) { $proc.Dispose() }
        }
    }
    $rows = foreach ($r in 1..$Rounds) {
        $order = @("local","hybrid")
        if ($r % 2 -eq 0) { [array]::Reverse($order) }
        foreach ($mode in $order) { Measure-HostRun $mode $r }
    }
    $rows | Export-Csv "$PSScriptRoot/results.csv" -NoTypeInformation -Encoding ASCII
    $rows | Format-Table -AutoSize
} finally { Pop-Location }
