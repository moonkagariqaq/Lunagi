$ErrorActionPreference='Stop'
$src="$PSScriptRoot\..\source"
$fx="$env:windir\Microsoft.NET\Framework64\v4.0.30319"
& "$fx\csc.exe" /nologo /codepage:65001 /target:winexe "/lib:$fx\WPF" /reference:WindowsBase.dll,PresentationCore.dll,PresentationFramework.dll,System.Xaml.dll "/resource:$src\lake.jpg,lake.jpg" "/win32icon:$src\Lunagi.ico" /out:Lunagi-Companion.exe "$PSScriptRoot\Companion.cs"
if($LASTEXITCODE){throw 'Compile failed'}
