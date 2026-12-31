[CmdletBinding()]
param(
    [string]$GoExe = 'go.exe',
    [string]$OutDir = (Join-Path $PSScriptRoot 'dist'),
    [switch]$Test
)
$ErrorActionPreference='Stop'
$go = (Get-Command $GoExe -CommandType Application -ErrorAction Stop | Select-Object -First 1).Source
$OutDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutDir)
if (Test-Path -LiteralPath $OutDir) { throw 'Specify a NEW folder with -OutDir. Existing releases and data are never overwritten.' }
$sdkFiles = @{
    'Microsoft.Web.WebView2.Core.dll' = '93698a7f03ad4eb61e011223bb705e3c1a2a8b8d0585208b0db3fb09c6367816'
    'Microsoft.Web.WebView2.WinForms.dll' = 'ef557532dbb4c668cb3a0d56b8aae45266ec7a2e175da6c20180abf9a97787e0'
    'WebView2Loader.dll' = 'dd047a017443d2464760e48a135908e95a87d4b2a08e12e2b60ce54d94596044'
}
foreach ($name in $sdkFiles.Keys) {
    $file = Join-Path $PSScriptRoot "JavDB\$name"
    if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $sdkFiles[$name]) {
        throw "Unexpected WebView2 SDK file: $name"
    }
}
$buildroot=Join-Path $PSScriptRoot '.build'
$local=@{
    GOENV='off'; GOWORK='off'; GO111MODULE='on'; GOTOOLCHAIN='local'
    GOSUMDB='off'; GOPROXY='off'; GOARCH='amd64'; GOAMD64='v1'; GOOS='windows'
    GOFLAGS='-buildvcs=false'; CGO_ENABLED='0'; GOROOT=(Split-Path -Parent (Split-Path -Parent $go))
    GOPATH="$buildroot\gopath"; GOCACHE="$buildroot\cache"; GOMODCACHE="$buildroot\modules"
    TMP="$buildroot\temp"; TEMP="$buildroot\temp"
    GOTELEMETRYDIR="$buildroot\telemetry"
    NAS_TEST_REPORT_DIR=(Join-Path $buildroot ([Guid]::NewGuid().ToString('N')))
}
$old=@{}
foreach ($key in $local.Keys) { $old[$key]=[Environment]::GetEnvironmentVariable($key,'Process') }
$work = Join-Path $buildroot ([Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
Copy-Item -Recurse -LiteralPath "$PSScriptRoot\source" -Destination "$work\source"
& "$PSScriptRoot\scripts\build-icon.ps1" -WorkDir $work
Push-Location -LiteralPath "$work\source"
try {
    foreach ($key in $local.Keys) { [Environment]::SetEnvironmentVariable($key,$local[$key],'Process') }
    foreach ($key in 'GOPATH','GOCACHE','GOMODCACHE','TEMP','GOTELEMETRYDIR','NAS_TEST_REPORT_DIR') {
        [IO.Directory]::CreateDirectory($local[$key]) | Out-Null
    }
    & $go version
    if ($LASTEXITCODE) { throw 'Check the Go SDK path.' }
    if ($Test) {
        & $go vet ./...
        if ($LASTEXITCODE) { throw 'Go vet failed.' }
        & $go test -v -count=1 ./...
        if ($LASTEXITCODE) { throw 'Go tests failed.' }
    }
    New-Item -ItemType Directory -Path $OutDir -ErrorAction Stop | Out-Null
    & $go build -trimpath '-ldflags=-s -w -X main.guiOnly=1' -o "$OutDir\LocalMedia.Core.exe" .
    if ($LASTEXITCODE) { throw 'Core build failed.' }
    & "$PSScriptRoot\build-shell.ps1" -OutputPath "$OutDir\LocalMedia.exe"
    foreach ($dir in 'JavDB','licenses') {
        New-Item -ItemType Directory -Path (Join-Path $OutDir $dir) | Out-Null
    }
    $docs = @('prefixes.txt','catalog.txt','Readme.txt','LICENSE','THIRD_PARTY.md','PRIVACY.md',
        'JavDB\LICENSE.txt','JavDB\NOTICE.txt','licenses\Go-LICENSE.txt',
        'licenses\x-image-LICENSE.txt','licenses\x-image-PATENTS.txt')
    foreach ($name in $docs) {
        Copy-Item -LiteralPath (Join-Path $PSScriptRoot $name) -Destination (Join-Path $OutDir $name)
    }
    foreach ($name in $sdkFiles.Keys) {
        Copy-Item -LiteralPath "$PSScriptRoot\JavDB\$name" -Destination "$OutDir\JavDB"
        Copy-Item -LiteralPath "$PSScriptRoot\JavDB\$name" -Destination $OutDir
    }
    & "$PSScriptRoot\scripts\build-helpers.ps1" -Destination "$OutDir\JavDB"
    Get-FileHash -LiteralPath "$OutDir\LocalMedia.exe","$OutDir\LocalMedia.Core.exe"
} finally {
    Pop-Location
    foreach ($key in $old.Keys) { [Environment]::SetEnvironmentVariable($key,$old[$key],'Process') }
}
