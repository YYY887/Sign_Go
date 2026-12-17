param(
    [Parameter(Mandatory = $true)][string]$Directory,
    [string]$Version = '0.0.0-dev',
    [string]$OutputDirectory = 'release\packages'
)

$ErrorActionPreference = 'Stop'
if ($Version -notmatch '^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$') { throw '版本格式无效' }
$Directory = (Resolve-Path -LiteralPath $Directory).Path
foreach ($private in @('.env', 'data', 'webview', 'desktop.log')) {
    if (Test-Path -LiteralPath (Join-Path $Directory $private)) {
        throw '公开发布包只允许无账号数据的构建目录，禁止包含真实配置、数据库或缓存'
    }
}
$installer = Join-Path $Directory 'SignHelpYou.msi'
if (-not (Test-Path -LiteralPath $installer -PathType Leaf)) { throw '缺少 SignHelpYou.msi' }
New-Item -ItemType Directory -Path $OutputDirectory -Force | Out-Null
$archive = Join-Path $OutputDirectory "SignHelpYou-v$Version-windows-amd64.msi"
Copy-Item -LiteralPath $installer -Destination $archive -Force
Write-Output $archive
