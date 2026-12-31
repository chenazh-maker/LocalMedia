# Emit VS_VERSION_INFO in the same .res as the icon, using the Go version
# constant. All keys are UTF-16 and nested values start on DWORD boundaries.
param([Parameter(Mandatory)][string]$Version, [Parameter(Mandatory)][IO.BinaryWriter]$Resource)
$ErrorActionPreference = 'Stop'
$parts = $Version.Split('.')
if ($parts.Count -ne 3) { throw 'Expected major.minor.patch' }
$ms = ([int][uint16]$parts[0] -shl 16) -bor [uint16]$parts[1]
$ls = [int][uint16]$parts[2] -shl 16
$stream = [IO.MemoryStream]::new()
$bin = [IO.BinaryWriter]::new($stream)
function Align-Field {
    while ($stream.Position % 4) { $bin.Write([byte]0) }
}
function Write-Wide([string]$Text) {
    $bin.Write([Text.Encoding]::Unicode.GetBytes($Text + [char]0))
}
function Start-Field([string]$Key,[uint16]$Size=0,[uint16]$Type=1) {
    Align-Field
    $pos = $stream.Position
    $bin.Write([uint16]0)
    $bin.Write($Size)
    $bin.Write($Type)
    Write-Wide $Key
    Align-Field
    return $pos
}
function Finish-Field([long]$Start) {
    $end = $stream.Position
    $stream.Position = $Start
    $bin.Write([uint16]($end-$Start))
    $stream.Position = $end
}
try {
    $top = Start-Field 'VS_VERSION_INFO' 52 0
    # VS_FIXEDFILEINFO: signature, structure, file and product versions,
    # flags, Win32 NT, application, subtype and file date.
    foreach ($v in @(0xFEEF04BD,0x10000,$ms,$ls,$ms,$ls,0x3F,0,0x40004,1,0,0,0)) {
        $bin.Write([int32]$v)
    }
    $strings = Start-Field 'StringFileInfo'
    $table = Start-Field '040904B0'
    $fields = [ordered]@{
        FileDescription='LocalMedia Core'
        FileVersion="$Version.0"
        InternalName='LocalMedia.Core'
        OriginalFilename='LocalMedia.Core.exe'
        ProductName='LocalMedia'
        ProductVersion=$Version
    }
    foreach ($entry in $fields.GetEnumerator()) {
        $field = Start-Field $entry.Key ($entry.Value.Length+1)
        Write-Wide $entry.Value
        Finish-Field $field
    }
    Finish-Field $table
    Finish-Field $strings
    $vars = Start-Field 'VarFileInfo'
    $pair = Start-Field 'Translation' 4 0
    $bin.Write([uint16]0x0409)
    $bin.Write([uint16]1200)
    Finish-Field $pair
    Finish-Field $vars
    Finish-Field $top
    Write-ResourceHeader $stream.Length 16 1
    $Resource.Write($stream.ToArray())
    while ($Resource.BaseStream.Position % 4) { $Resource.Write([byte]0) }
} finally {
    $bin.Dispose()
    $stream.Dispose()
}
