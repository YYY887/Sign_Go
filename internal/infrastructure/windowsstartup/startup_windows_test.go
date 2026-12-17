package windowsstartup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteShortcut(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "本机 数据")
	startup, err := New(directory)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "SignHelpYou.lnk")
	if err := startup.writeShortcut(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		t.Fatalf("invalid shortcut: %v", info)
	}
}
