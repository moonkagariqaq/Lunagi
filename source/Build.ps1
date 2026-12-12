param([switch]$Preview)
$ErrorActionPreference = 'Stop'
$projectDir = $PSScriptRoot
$packageDir = Split-Path -Parent $projectDir
$goCommand = Get-Command go -ErrorAction Stop
Push-Location (Join-Path $projectDir 'EsurfingGo')
try {
    & $goCommand.Source test . ./network ./utils
    if ($LASTEXITCODE -ne 0) { throw 'Core tests failed' }
    & $goCommand.Source build -trimpath -o (Join-Path $packageDir 'campus-core.exe') .
    if ($LASTEXITCODE -ne 0) { throw 'Core build failed' }
} finally { Pop-Location }
$compilerPath = Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$corePath = Join-Path $packageDir 'campus-core.exe'
$sourcePath = Join-Path $projectDir 'CampusLink.cs'
$outputPath = Join-Path $packageDir 'Lunagi.exe'
$options=@()
if($Preview){$options+="/define:PREVIEW";$outputPath=Join-Path $packageDir "Preview.exe"}
& $compilerPath @options /optimize+ /nologo /codepage:65001 "/win32icon:$projectDir\Lunagi.ico" "/resource:$projectDir\Mark.png,Mark.png" "/lib:$env:windir\Microsoft.NET\Framework64\v4.0.30319\WPF" /reference:WindowsBase.dll /reference:PresentationCore.dll /reference:PresentationFramework.dll /reference:System.Xaml.dll /reference:System.Web.dll /target:winexe "/out:$outputPath" "/resource:$corePath,campus-core" "/resource:$packageDir\DISCLAIMER.md,DISCLAIMER.md" "/resource:$packageDir\PRIVACY.md,PRIVACY.md" "/resource:$projectDir\lake.jpg,lake.jpg" "/resource:$projectDir\forest.jpg,forest.jpg" "/resource:$projectDir\beach.jpg,beach.jpg" /reference:System.Windows.Forms.dll /reference:System.Drawing.dll /reference:System.Web.Extensions.dll /reference:System.ServiceProcess.dll /reference:System.Security.dll $sourcePath "$projectDir\V2.cs" "$projectDir\Router.cs" "$projectDir\Mobile.cs" "$projectDir\Palette.cs"
if ($LASTEXITCODE -ne 0) { throw 'GUI build failed. Close the existing Lunagi window first.' }
Write-Output 'Build completed.'
