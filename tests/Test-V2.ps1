$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
$csc=Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$mockExe=Join-Path ([IO.Path]::GetTempPath()) ('CampusLink-mock-'+[guid]::NewGuid()+'.exe')
$harnessExe=Join-Path ([IO.Path]::GetTempPath()) ('CampusLink-harness-'+[guid]::NewGuid()+'.exe')
try {
    & $csc /nologo /target:exe "/out:$mockExe" (Join-Path $PSScriptRoot 'V2Mock.cs')
    if ($LASTEXITCODE) { throw 'Mock compile failed' }
    & $csc /nologo /target:exe /codepage:65001 "/win32icon:$root\source\Lunagi.ico" "/resource:$root\source\Mark.png,Mark.png" "/lib:$env:windir\Microsoft.NET\Framework64\v4.0.30319\WPF" /reference:WindowsBase.dll /reference:PresentationCore.dll /reference:PresentationFramework.dll /reference:System.Xaml.dll /reference:System.Web.dll /main:MainWindow "/out:$harnessExe" "/resource:$mockExe,campus-core" "/resource:$root\source\lake.jpg,lake.jpg" "/resource:$root\source\forest.jpg,forest.jpg" "/resource:$root\source\beach.jpg,beach.jpg" /reference:System.Windows.Forms.dll /reference:System.Drawing.dll /reference:System.Web.Extensions.dll /reference:System.ServiceProcess.dll /reference:System.Security.dll (Join-Path $root 'source\CampusLink.cs') (Join-Path $root 'source\V2.cs') (Join-Path $root 'source\Router.cs') (Join-Path $root 'source\Mobile.cs') (Join-Path $root 'source\Palette.cs') (Join-Path $PSScriptRoot 'V2Harness.cs')
    if ($LASTEXITCODE) { throw 'Harness compile failed' }
    $env:CL_TEST_ROOT=$root
    & $harnessExe @args
    if ($LASTEXITCODE) { throw 'Recovery harness failed' }
} finally {
    foreach ($file in @($mockExe, $harnessExe)) {
        if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file }
    }
}
