param([Parameter(Mandatory = $true)][string]$Executable)

$ErrorActionPreference = 'Stop'
$Executable = (Resolve-Path -LiteralPath $Executable).Path
$versionInfo = [Diagnostics.FileVersionInfo]::GetVersionInfo($Executable)
if (-not $versionInfo.FileVersion -or $versionInfo.ProductName -ne 'SignHelpYou') {
    throw 'EXE 缺少 Windows 产品名称或文件版本资源'
}
$tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$fixture = [IO.Path]::GetFullPath((Join-Path $tempRoot ('signhelpyou-smoke-' + [Guid]::NewGuid().ToString('N'))))
if (-not $fixture.StartsWith($tempRoot, [StringComparison]::OrdinalIgnoreCase)) {
    throw '临时验证目录超出预期范围'
}
New-Item -ItemType Directory -Path $fixture | Out-Null
try {
    $keyBytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($keyBytes) } finally { $rng.Dispose() }
    $key = [Convert]::ToBase64String($keyBytes)
    $config = "APP_DATA_KEY=$key`nAPP_DB_PATH=data/signweb.db`nDESKTOP_BACKGROUND_TASKS=false`nSMTP_ENABLED=false`nAUTO_CHECKIN_ENABLED=false`n"
    [IO.File]::WriteAllText((Join-Path $fixture '.env'), $config, [Text.UTF8Encoding]::new($false))
    foreach ($mode in @('--init', '--check')) {
        $stdout = Join-Path $fixture 'stdout.json'
        $stderr = Join-Path $fixture 'stderr.txt'
        $arguments = @($mode, '--data-dir', ('"' + $fixture + '"'))
        $process = Start-Process -FilePath $Executable -ArgumentList $arguments -WindowStyle Hidden -Wait -PassThru -RedirectStandardOutput $stdout -RedirectStandardError $stderr
        if ($process.ExitCode -ne 0) {
            throw "桌面预检 $mode 失败：$([IO.File]::ReadAllText($stderr))"
        }
        $result = [IO.File]::ReadAllText($stdout) | ConvertFrom-Json
        if ($mode -eq '--check' -and ($result.status -ne 'ok' -or $result.accounts -ne 0 -or $result.backgroundTasks -ne $false -or $result.embeddedFrontend -ne $true -or $result.authentication -ne 'desktop')) {
            throw '桌面预检结果无效'
        }
    }
    Write-Output '桌面预检通过：初始化、SQLite 解密和内嵌页面正常，未运行签到/续期或发送邮件。'
} finally {
    $resolvedFixture = [IO.Path]::GetFullPath($fixture)
    if ($resolvedFixture.StartsWith($tempRoot, [StringComparison]::OrdinalIgnoreCase)) {
        Remove-Item -LiteralPath $resolvedFixture -Recurse -Force
    }
}
