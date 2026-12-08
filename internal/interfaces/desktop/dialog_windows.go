package desktop

import "golang.org/x/sys/windows"

// ShowError displays startup errors even when the GUI executable has no console.
func ShowError(message string) {
	title, _ := windows.UTF16PtrFromString("SignHelpYou · 启动失败")
	text, _ := windows.UTF16PtrFromString(message)
	_, _ = windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
}
