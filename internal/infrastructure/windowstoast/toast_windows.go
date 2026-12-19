// Package windowstoast sends local notifications through Windows.
package windowstoast

import (
	"context"
	"encoding/xml"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// Keep the identity in sync with the MSI Start menu shortcut. The script is
// fixed. Toast text is XML-escaped and passed through standard input.
const send = `$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
$null = [Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType=WindowsRuntime]
$null = [Windows.UI.Notifications.ToastNotification, Windows.UI.Notifications, ContentType=WindowsRuntime]
$null = [Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType=WindowsRuntime]
$notifier = [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('SignHelpYou.Desktop')
$setting = [string]$notifier.Setting
if ($setting -and $setting -ne 'Enabled') { throw "Windows notification setting: $setting" }
$reader = [System.IO.StreamReader]::new([Console]::OpenStandardInput(), [System.Text.Encoding]::UTF8)
$xml = [Windows.Data.Xml.Dom.XmlDocument]::new()
$xml.LoadXml($reader.ReadToEnd())
$notifier.Show([Windows.UI.Notifications.ToastNotification]::new($xml))
`

// Show submits one toast with the installed application's identity.
func Show(ctx context.Context, title, detail string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return fmt.Errorf("find Windows system directory: %w", err)
	}
	var payload strings.Builder
	payload.WriteString("<toast><visual><binding template=\"ToastGeneric\"><text>")
	_ = xml.EscapeText(&payload, []byte(title))
	payload.WriteString("</text><text>")
	_ = xml.EscapeText(&payload, []byte(detail))
	payload.WriteString("</text></binding></visual></toast>")

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	powerShell := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, powerShell, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", send)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = strings.NewReader(payload.String())
	if output, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Windows notification: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
