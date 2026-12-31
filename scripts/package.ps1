[CmdletBinding()]
param(
    [string]$GoExe = 'go.exe',
    [string]$Output = (Join-Path $PSScriptRoot '..\release')
)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath "$PSScriptRoot\..").Path
$Output = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if (Test-Path -LiteralPath $Output) { throw 'Choose a new release folder.' }
$label = 'LocalMedia-0.1.6'
# Source archives include the artwork. Reject embedded provenance/text
# records before producing matching release artifacts.
$pngs = @(Get-Item -LiteralPath "$root\ui\brand.png") + @(Get-ChildItem -LiteralPath "$root\docs\images" -Filter '*.png' -File)
foreach ($png in $pngs) {
    $bytes = [IO.File]::ReadAllBytes($png.FullName)
    if ([BitConverter]::ToString($bytes,0,8) -ne '89-50-4E-47-0D-0A-1A-0A') { throw "Invalid PNG: $png" }
    $type = ''
    for ($pos = 8; $pos -lt $bytes.Length; $pos += 12 + $length) {
        if ($pos + 12 -gt $bytes.Length) { throw "Truncated PNG: $png" }
        $length = [Net.IPAddress]::NetworkToHostOrder([BitConverter]::ToInt32($bytes,$pos))
        $type = [Text.Encoding]::ASCII.GetString($bytes,$pos+4,4)
        if ($length -lt 0 -or $length -gt $bytes.Length-$pos-12) { throw "Bad PNG chunk: $png" }
        if ($type -cin @('caBX','eXIf','tEXt','zTXt','iTXt','tIME')) { throw "Review PNG metadata ($type): $png" }
    }
    if ($type -cne 'IEND') { throw "Incomplete PNG: $png" }
}
$build = Join-Path $root ('.build\package-' + [Guid]::NewGuid().ToString('N'))
& "$root\build.ps1" -Test -GoExe $GoExe -OutDir $build
$product = (Get-Item -LiteralPath "$build\LocalMedia.exe").VersionInfo.ProductVersion
if ("LocalMedia-$product" -ne $label) { throw 'Executable and package version differ.' }
$core = (Get-Item -LiteralPath "$build\LocalMedia.Core.exe").VersionInfo
if ($core.ProductVersion -ne $product -or $core.FileVersion -ne "$product.0") {
    throw 'Core and desktop version resources differ.'
}
foreach ($entry in 'source\main.go','ui\index.html','Readme.txt','README.md','CHANGELOG.md') {
    $text = [IO.File]::ReadAllText((Join-Path $root $entry))
    if (!$text.Contains($product)) { throw "Check version in $entry" }
}
$files = @(
    'LocalMedia.exe','LocalMedia.Core.exe','prefixes.txt','catalog.txt','Readme.txt',
    'PRIVACY.md','LICENSE','THIRD_PARTY.md',
    'JavDB/GoogleWindow.exe','JavDB/JavDBWindow.exe','JavDB/LICENSE.txt','JavDB/NOTICE.txt',
    'licenses/Go-LICENSE.txt','licenses/x-image-LICENSE.txt','licenses/x-image-PATENTS.txt'
)
foreach ($name in 'Microsoft.Web.WebView2.Core.dll','Microsoft.Web.WebView2.WinForms.dll','WebView2Loader.dll') {
    $files += $name,"JavDB/$name"
}
$actual = @(Get-ChildItem -LiteralPath $build -Recurse -Force -File | ForEach-Object {
    $_.FullName.Substring($build.Length + 1).Replace('\','/')
})
if (Compare-Object $files $actual) { throw 'Unexpected package contents.' }
New-Item -ItemType Directory -Path $Output | Out-Null
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$file = "$label-Windows-x64.zip"
$path = Join-Path $Output $file
$zip = [IO.Compression.ZipFile]::Open($path,[IO.Compression.ZipArchiveMode]::Create)
try {
    foreach ($item in $files) {
        [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,"$build\$item","$label/$item")
    }
} finally { $zip.Dispose() }
$sha = (Get-FileHash -Algorithm SHA256 -LiteralPath $path).Hash.ToLowerInvariant()
Set-Content -LiteralPath "$Output\SHA256SUMS.txt" -Value "$sha  $file" -Encoding ascii
Write-Output "Created $path"
