param(
    [string]$SnapshotPath,
    [string]$OutputDirectory,
    [string]$Version = '0.0.0-dev'
)

$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
if ($Version -notmatch '^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$') {
    throw 'Version 必须是 SemVer，例如 1.0.0 或 1.1.0-beta.1'
}
if (-not $OutputDirectory) {
    $OutputDirectory = Join-Path $projectRoot 'release\desktop-install'
}
$OutputDirectory = [IO.Path]::GetFullPath($OutputDirectory)

if ($SnapshotPath) {
    $SnapshotPath = (Resolve-Path -LiteralPath $SnapshotPath).Path
    foreach ($item in @('.env', 'data\signweb.db')) {
        if (-not (Test-Path -LiteralPath (Join-Path $SnapshotPath $item) -PathType Leaf)) {
            throw "数据库快照缺少 $item"
        }
    }
}

$previousCgo = $env:CGO_ENABLED
$configPath = Join-Path $projectRoot 'cmd\desktop\wails.json'
$originalConfig = [IO.File]::ReadAllText($configPath)
$buildConfig = $originalConfig | ConvertFrom-Json
$coreVersion = ($Version -split '-')[0]
$buildConfig.info.productVersion = $coreVersion
$buildConfig.info.fileVersion = "$coreVersion.0"
$commit = (git -C $projectRoot rev-parse --short HEAD 2>$null)
if ($LASTEXITCODE -ne 0 -or -not $commit) { $commit = 'unknown' }
try {
    [IO.File]::WriteAllText($configPath, ($buildConfig | ConvertTo-Json -Depth 10), [Text.UTF8Encoding]::new($false))
    $env:CGO_ENABLED = '0'
    Push-Location (Join-Path $projectRoot 'cmd\desktop')
    try {
        wails build -platform windows/amd64 -trimpath -skipbindings -nosyncgomod -ldflags "-X main.version=$Version -X main.commit=$commit"
        if ($LASTEXITCODE -ne 0) { throw 'Wails 构建失败' }
    } finally {
        Pop-Location
    }
} finally {
    [IO.File]::WriteAllText($configPath, $originalConfig, [Text.UTF8Encoding]::new($false))
    if ($null -eq $previousCgo) {
        Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    } else {
        $env:CGO_ENABLED = $previousCgo
    }
}

New-Item -ItemType Directory -Path $OutputDirectory -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $projectRoot 'cmd\desktop\build\bin\SignHelpYou.exe') -Destination (Join-Path $OutputDirectory 'SignHelpYou.exe') -Force
& (Join-Path $PSScriptRoot 'build-msi.ps1') -Executable (Join-Path $OutputDirectory 'SignHelpYou.exe') -Version $Version -OutputFile (Join-Path $OutputDirectory 'SignHelpYou.msi')
if ($SnapshotPath) {
    $configExists = Test-Path -LiteralPath (Join-Path $OutputDirectory '.env')
    $databaseExists = Test-Path -LiteralPath (Join-Path $OutputDirectory 'data\signweb.db')
    if ($configExists -ne $databaseExists) {
        throw '输出目录中的配置和数据库不完整，请换用新的输出目录，以免密钥与数据库不匹配'
    }
    if (-not $configExists) {
        New-Item -ItemType Directory -Path (Join-Path $OutputDirectory 'data') -Force | Out-Null
        Copy-Item -LiteralPath (Join-Path $SnapshotPath '.env') -Destination (Join-Path $OutputDirectory '.env')
        Copy-Item -LiteralPath (Join-Path $SnapshotPath 'data\signweb.db') -Destination (Join-Path $OutputDirectory 'data\signweb.db')
    }
}
Copy-Item -LiteralPath (Join-Path $projectRoot 'docs\desktop.md') -Destination (Join-Path $OutputDirectory '使用说明.md') -Force
Copy-Item -LiteralPath (Join-Path $projectRoot '.env.example') -Destination (Join-Path $OutputDirectory '.env.example') -Force
