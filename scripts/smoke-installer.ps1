param([Parameter(Mandatory = $true)][string]$Executable)

$ErrorActionPreference = 'Stop'
$Executable = (Resolve-Path -LiteralPath $Executable).Path
$tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$fixture = Join-Path $tempRoot ('signhelpyou-msi-' + [Guid]::NewGuid().ToString('N'))
$programDirectory = Join-Path $env:LOCALAPPDATA 'Programs\SignHelpYou Installer Test'
$dataDirectory = Join-Path $fixture 'user-data'
$installedExe = Join-Path $programDirectory 'SignHelpYou.exe'
$database = Join-Path $dataDirectory 'data\signweb.db'
$config = Join-Path $dataDirectory '.env'
$startupShortcut = Join-Path ([Environment]::GetFolderPath('Startup')) 'SignHelpYou Installer Test.lnk'
if (Test-Path -LiteralPath $startupShortcut) { throw '已存在 MSI 测试用开机自启快捷方式' }
if (Test-Path -LiteralPath $programDirectory) { throw '已存在 MSI 测试程序目录' }

function Invoke-Installer($Mode, $Package, $LogName) {
    $logPath = Join-Path $fixture $LogName
    $arguments = @($Mode, ('"' + $Package + '"'), '/qn', '/norestart', '/l*v', ('"' + $logPath + '"'))
    $process = Start-Process -FilePath msiexec.exe -ArgumentList $arguments -WindowStyle Hidden -Wait -PassThru
    if ($process.ExitCode -ne 0) {
        Get-Content -LiteralPath $logPath -Tail 35 -ErrorAction SilentlyContinue | Write-Host
        throw "MSI 操作 $LogName 失败，退出码 $($process.ExitCode)"
    }
}

function Get-DesktopReport($Mode) {
    $output = Join-Path $fixture 'desktop.json'
    $errorLog = Join-Path $fixture 'desktop-error.txt'
    $arguments = @($Mode, '--data-dir', ('"' + $dataDirectory + '"'))
    $process = Start-Process -FilePath $installedExe -ArgumentList $arguments -WindowStyle Hidden -Wait -PassThru -RedirectStandardOutput $output -RedirectStandardError $errorLog
    if ($process.ExitCode -ne 0) { throw "桌面预检失败：$(Get-Content -LiteralPath $errorLog -Raw)" }
    Get-Content -LiteralPath $output -Raw | ConvertFrom-Json
}

function Assert-UserData {
    if ($databaseHash -ne (Get-FileHash -LiteralPath $database).Hash -or
        $configHash -ne (Get-FileHash -LiteralPath $config).Hash) {
        throw 'MSI 改变了用户数据库或配套密钥'
    }
}

function Assert-NotificationShortcut {
    $shell = New-Object -ComObject Shell.Application
    $programs = $shell.NameSpace([Environment]::GetFolderPath('Programs'))
    $shortcut = $programs.ParseName('SignHelpYou Installer Test.lnk')
    if (-not $shortcut -or $shortcut.ExtendedProperty('System.AppUserModel.ID') -ne 'SignHelpYou.InstallerTest') {
        throw '开始菜单快捷方式缺少 Windows 通知标识'
    }
}

New-Item -ItemType Directory -Path $fixture | Out-Null
$first = Join-Path $fixture 'previous.msi'
$next = Join-Path $fixture 'next.msi'
$cleanupPackage = $null
try {
    & (Join-Path $PSScriptRoot 'build-msi.ps1') -Executable $Executable -Version 1.0.0 -OutputFile $first -TestPackage
    & (Join-Path $PSScriptRoot 'build-msi.ps1') -Executable $Executable -Version 1.0.1 -OutputFile $next -TestPackage
    Invoke-Installer '/i' $first 'install.log'
    $cleanupPackage = $first
    Assert-NotificationShortcut
    if ((Get-FileHash -LiteralPath $installedExe).Hash -ne (Get-FileHash -LiteralPath $Executable).Hash) {
        throw '安装的可执行文件与构建产物不一致'
    }
    $null = Get-DesktopReport '--init'
    $report = Get-DesktopReport '--check'
    if ($report.authentication -ne 'desktop' -or $report.accounts -ne 0) { throw '桌面首次启动结果无效' }
    $databaseHash = (Get-FileHash -LiteralPath $database).Hash
    $configHash = (Get-FileHash -LiteralPath $config).Hash
    New-Item -ItemType File -Path $startupShortcut | Out-Null

    Invoke-Installer '/i' $next 'upgrade.log'
    $cleanupPackage = $next
    Assert-UserData
    Assert-NotificationShortcut
    if (-not (Test-Path -LiteralPath $startupShortcut)) { throw '升级删除了开机自启快捷方式' }
    $report = Get-DesktopReport '--check'
    if ($report.status -ne 'ok' -or $report.authentication -ne 'desktop') { throw '升级后桌面预检失败' }

    Invoke-Installer '/x' $next 'uninstall.log'
    $cleanupPackage = $null
    if (Test-Path -LiteralPath $installedExe) {
        throw '卸载未清理程序'
    }
    if (Test-Path -LiteralPath $startupShortcut) {
        Select-String -Path (Join-Path $fixture 'uninstall.log') -Pattern 'StartupFolder|RemoveFiles|FileRemove|Component: DesktopProgram' | Write-Host
        throw '卸载未清理开机自启快捷方式'
    }
    Assert-UserData
    Write-Output 'MSI 验证通过：安装、免登录预检、升级保留数据和自启、卸载保留数据并清理自启。'
} finally {
    if ($cleanupPackage) {
        $arguments = @('/x', ('"' + $cleanupPackage + '"'), '/qn', '/norestart')
        Start-Process -FilePath msiexec.exe -ArgumentList $arguments -WindowStyle Hidden -Wait
    }
    Remove-Item -LiteralPath $startupShortcut -ErrorAction SilentlyContinue
    $resolved = (Resolve-Path -LiteralPath $fixture).Path
    if ($resolved.StartsWith($tempRoot, [StringComparison]::OrdinalIgnoreCase)) {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
