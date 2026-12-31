[CmdletBinding()]
param(
    [string]$PagePath = (Join-Path $PSScriptRoot 'ui\index.html'),
    [string]$IconPath = (Join-Path $PSScriptRoot 'ui\app.ico'),
    [string]$OutputPath = (Join-Path $PSScriptRoot 'LocalMedia.exe')
)
$ErrorActionPreference = 'Stop'
$csc = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$dll = Join-Path $PSScriptRoot 'JavDB'
$arguments = @(
    '/nologo', '/target:winexe', '/platform:x64', '/optimize+', '/codepage:65001',
    '/utf8output', '/warn:4', '/reference:System.Drawing.dll', '/reference:System.Windows.Forms.dll',
    '/reference:System.Web.Extensions.dll',
    "/reference:$dll\Microsoft.Web.WebView2.Core.dll",
    "/reference:$dll\Microsoft.Web.WebView2.WinForms.dll",
    "/resource:$PagePath,LocalMedia.index.html",
    "/resource:$PSScriptRoot\source\locales\en-US.json,LocalMedia.en.json",
    "/win32icon:$IconPath", "/out:$OutputPath",
    (Join-Path $PSScriptRoot 'ui\Desktop.cs')
)
if ((Get-Item -LiteralPath $PagePath).Length -ge 2MB) { throw 'Embedded HTML exceeds WebView2 NavigateToString limit.' }
& $csc @arguments
if ($LASTEXITCODE -ne 0) { throw "Desktop compiler exit code $LASTEXITCODE" }
