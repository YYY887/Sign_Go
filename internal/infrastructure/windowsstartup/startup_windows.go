// Package windowsstartup manages this application's shortcut in the Windows
// Startup folder for the current user.
package windowsstartup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// Controller reads and changes the current user's startup shortcut.
type Controller struct {
	executable string
	dataDir    string
}

// New creates a startup controller for the running executable and its data directory.
func New(dataDir string) (*Controller, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return &Controller{executable: executable, dataDir: dataDir}, nil
}

func shortcutPath() (string, error) {
	folder, err := windows.KnownFolderPath(windows.FOLDERID_Startup, windows.KF_FLAG_DONT_VERIFY)
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, "SignHelpYou.lnk"), nil
}

// Enabled reports whether the application's startup shortcut exists.
func (c *Controller) Enabled() (bool, error) {
	path, err := shortcutPath()
	if err != nil {
		return false, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode().IsRegular(), nil
}

// SetEnabled adds or removes the shortcut for this application only.
func (c *Controller) SetEnabled(enabled bool) error {
	path, err := shortcutPath()
	if err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("自启快捷方式路径不是普通文件")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return c.writeShortcut(path)
}

func (c *Controller) writeShortcut(path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oleErr *ole.OleError
		if !errors.As(err, &oleErr) || oleErr.Code() != 1 { // S_FALSE is also success.
			return fmt.Errorf("初始化 Windows 快捷方式接口: %w", err)
		}
	}
	defer ole.CoUninitialize()
	object, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return err
	}
	defer object.Release()
	shell, err := object.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer shell.Release()
	result, err := oleutil.CallMethod(shell, "CreateShortcut", path)
	if err != nil {
		return err
	}
	defer result.Clear()
	link := result.ToIDispatch()
	if link == nil {
		return errors.New("Windows 未返回快捷方式对象")
	}
	for _, property := range []struct{ name, value string }{
		{"TargetPath", c.executable},
		{"Arguments", windows.ComposeCommandLine([]string{"--start-in-tray", "--data-dir", c.dataDir})},
		{"WorkingDirectory", filepath.Dir(c.executable)},
		{"Description", "SignHelpYou"},
	} {
		value, err := oleutil.PutProperty(link, property.name, property.value)
		if value != nil {
			_ = value.Clear()
		}
		if err != nil {
			return err
		}
	}
	saved, err := oleutil.CallMethod(link, "Save")
	if saved != nil {
		_ = saved.Clear()
	}
	return err
}
