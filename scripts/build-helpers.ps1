param([Parameter(Mandatory)][string]$Destination)
$ErrorActionPreference = 'Stop'
$csc = "$env:WINDIR\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
$refs = @('/reference:System.Windows.Forms.dll','/reference:System.Drawing.dll',
    "/reference:$Destination\Microsoft.Web.WebView2.Core.dll",
    "/reference:$Destination\Microsoft.Web.WebView2.WinForms.dll")
foreach ($name in 'JavDBWindow','GoogleWindow') {
    $options = @('/nologo','/target:winexe','/platform:x64','/optimize+','/codepage:65001') + $refs
    if ($name -eq 'GoogleWindow') { $options += '/reference:System.Web.dll' }
    & $csc @options "/out:$Destination\$name.exe" "$PSScriptRoot\..\source\$name.cs"
    if ($LASTEXITCODE) { throw "Failed building $name" }
}
