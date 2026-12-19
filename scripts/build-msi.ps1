param(
    [Parameter(Mandatory = $true)][string]$Executable,
    [Parameter(Mandatory = $true)][string]$Version,
    [Parameter(Mandatory = $true)][string]$OutputFile,
    [switch]$TestPackage
)

$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
$Executable = (Resolve-Path -LiteralPath $Executable).Path
$OutputFile = [IO.Path]::GetFullPath($OutputFile)
if ([IO.Path]::GetExtension($OutputFile) -ne '.msi') { throw '安装产物必须使用 .msi 扩展名' }
if ($Version -notmatch '^(\d+)\.(\d+)\.(\d+)(?:-[0-9A-Za-z.-]+)?$' -or
    [int]$Matches[1] -gt 255 -or [int]$Matches[2] -gt 255 -or [int]$Matches[3] -gt 65535) {
    throw '版本号超出 Windows Installer 支持的范围'
}
$productVersion = '{0}.{1}.{2}' -f [int]$Matches[1], [int]$Matches[2], [int]$Matches[3]
$productName = if ($TestPackage) { 'SignHelpYou Installer Test' } else { 'SignHelpYou' }
$toastAppID = if ($TestPackage) { 'SignHelpYou.InstallerTest' } else { 'SignHelpYou.Desktop' }
$upgradeCode = if ($TestPackage) { '874BA95A-B627-4AF0-B58A-68A9C9184940' } else { '80112FA8-2F78-4BFB-A6BB-36737A6F613D' }
$programComponent = if ($TestPackage) { 'EEB59223-4383-4B85-8514-B7BE8A735BC0' } else { '17C4A284-3719-4755-AE52-F23610B3F435' }

$toolDirectory = Join-Path $projectRoot 'release\tools\wix-3.14.1'
$candle = Join-Path $toolDirectory 'candle.exe'
$light = Join-Path $toolDirectory 'light.exe'
if (-not (Test-Path -LiteralPath $candle) -or -not (Test-Path -LiteralPath $light)) {
    New-Item -ItemType Directory -Path $toolDirectory -Force | Out-Null
    $archive = Join-Path $toolDirectory 'wix314-binaries.zip'
    $url = 'https://github.com/wixtoolset/wix3/releases/download/wix3141rtm/wix314-binaries.zip'
    & curl.exe --fail --silent --show-error --location --retry 3 --connect-timeout 15 --max-time 120 --output $archive $url
    if ($LASTEXITCODE -ne 0) { throw '下载 WiX 构建工具失败' }
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne '6AC824E1642D6F7277D0ED7EA09411A508F6116BA6FAE0AA5F2C7DAA2FF43D31') {
        throw 'WiX 构建工具的 SHA-256 校验失败'
    }
    Expand-Archive -LiteralPath $archive -DestinationPath $toolDirectory -Force
}

New-Item -ItemType Directory -Path (Split-Path -Parent $OutputFile) -Force | Out-Null
$objectFile = "$OutputFile.wixobj"
$source = Join-Path $projectRoot 'cmd\desktop\installer\SignHelpYou.wxs'
$documentation = Join-Path $projectRoot 'docs\desktop.md'
$icon = Join-Path $projectRoot 'internal\interfaces\desktop\tray.ico'
try {
    & $candle -nologo -arch x64 "-dVersion=$productVersion" "-dProductName=$productName" "-dToastAppID=$toastAppID" "-dUpgradeCode=$upgradeCode" "-dProgramComponent=$programComponent" "-dAppExe=$Executable" "-dDocumentation=$documentation" "-dAppIcon=$icon" -out $objectFile $source
    if ($LASTEXITCODE -ne 0) { throw 'WiX 编译失败' }
    & $light -nologo -spdb -out $OutputFile $objectFile
    if ($LASTEXITCODE -ne 0) { throw 'MSI 链接失败' }
} finally {
    Remove-Item -LiteralPath $objectFile -ErrorAction SilentlyContinue
}
Write-Output "MSI 已构建：$OutputFile"
