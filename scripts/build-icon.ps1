# Build an x64 Go resource object from the tracked ICO using .NET Framework.
param([Parameter(Mandatory)][string]$WorkDir)
$ErrorActionPreference = 'Stop'
$icon = [IO.File]::ReadAllBytes((Join-Path $PSScriptRoot '..\ui\app.ico'))
$count = [BitConverter]::ToUInt16($icon, 4)
if ([BitConverter]::ToUInt32($icon,0) -ne 65536 -or $count -lt 1) { throw 'Invalid icon' }

function Write-ResourceHeader([int]$size,[int]$kind,[int]$id) {
    $writer.Write($size)
    $writer.Write(32)
    foreach ($v in @(65535,$kind,65535,$id)) { $writer.Write([uint16]$v) }
    $writer.Write(0)
    $writer.Write(0x1030)
    $writer.Write([int64]0)
}
$writer = [IO.BinaryWriter]::new([IO.File]::Create((Join-Path $WorkDir 'icon.res')))
try {
    Write-ResourceHeader 0 0 0
    for ($i=0; $i -lt $count; $i++) {
        $entry = 6 + 16*$i
        $size = [BitConverter]::ToInt32($icon,$entry+8)
        $offset = [BitConverter]::ToInt32($icon,$entry+12)
        Write-ResourceHeader $size 3 ($i+1)
        $writer.Write($icon,$offset,$size)
        while ($writer.BaseStream.Position % 4) { $writer.Write([byte]0) }
    }
    Write-ResourceHeader (6+14*$count) 14 1
    $writer.Write($icon,0,6)
    for ($i=0; $i -lt $count; $i++) {
        $writer.Write($icon,(6+16*$i),12)
        $writer.Write([uint16]($i+1))
    }
    while ($writer.BaseStream.Position % 4) { $writer.Write([byte]0) }
    $main = [IO.File]::ReadAllText("$WorkDir\source\main.go")
    if ($main -notmatch 'const desktopVersion = "(\d+\.\d+\.\d+)"') { throw 'Missing core version' }
    & "$PSScriptRoot\core-version.ps1" -Version $Matches[1] -Resource $writer
} finally { $writer.Dispose() }

Push-Location -LiteralPath $WorkDir
try {
    & "$env:WINDIR\Microsoft.NET\Framework64\v4.0.30319\cvtres.exe" /nologo /machine:x64 /out:icon.obj icon.res
    if ($LASTEXITCODE) { throw 'cvtres failed' }
    # Go does not consume cvtres compiler-only absolute symbols. Skip the
    # leading records, adjusting the COFF table and its relocation indices.
    $obj = [IO.File]::ReadAllBytes("$WorkDir\icon.obj")
    function Read-Word([int]$at) { [BitConverter]::ToUInt16($obj,$at) }
    function Read-Dword([int]$at) { [BitConverter]::ToInt32($obj,$at) }
    function Set-Dword([int]$at,[int]$value) { [BitConverter]::GetBytes($value).CopyTo($obj,$at) }
    $symbols = Read-Dword 8
    $n = Read-Dword 12
    $skip = 0
    while ($skip -lt $n) {
        $at = $symbols+18*$skip
        if ((Read-Word ($at+12)) -ne 65535) { break }
        $name = [Text.Encoding]::ASCII.GetString($obj,$at,8)
        if ($name -notin @('@comp.id','@feat.00') -or $obj[$at+17]) { throw 'Unexpected COFF symbol' }
        $skip++
    }
    for ($i=0; $i -lt (Read-Word 2); $i++) {
        $header = 20+40*$i
        $start = Read-Dword ($header+24)
        for ($j=0; $j -lt (Read-Word ($header+32)); $j++) {
            $at = $start+10*$j+4
            $ref = Read-Dword $at
            if ($ref -lt $skip) { throw 'Unexpected COFF relocation' }
            Set-Dword $at ($ref-$skip)
        }
    }
    Set-Dword 8 ($symbols+18*$skip)
    Set-Dword 12 ($n-$skip)
    [IO.File]::WriteAllBytes("$WorkDir\source\brand_windows_amd64.syso",$obj)
} finally { Pop-Location }
