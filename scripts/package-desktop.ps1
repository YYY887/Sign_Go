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
$files = @('SignHelpYou.exe', '使用说明.md', '.env.example') | ForEach-Object {
    $path = Join-Path $Directory $_
    if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "缺少发布文件 $_" }
    $path
}
New-Item -ItemType Directory -Path $OutputDirectory -Force | Out-Null
$archive = Join-Path $OutputDirectory "SignHelpYou-v$Version-windows-amd64.zip"
Compress-Archive -LiteralPath $files -DestinationPath $archive -CompressionLevel Optimal -Force
Write-Output $archive
