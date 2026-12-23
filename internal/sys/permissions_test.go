package sys

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPermissionTerminal(t *testing.T) {
	for program, want := range map[string]string{"Apple_Terminal": "Terminal", "iTerm.app": "iTerm2", "ghostty": "Ghostty", "WarpTerminal": "Warp", "vscode": "Visual Studio Code", "unknown": "Unknown terminal"} {
		if got := TerminalName(program); got != want {
			t.Errorf("got %s for %s", got, program)
		}
	}
}
func TestPermissionOpenAllowlist(t *testing.T) {
	calls := 0
	for _, panel := range []string{"AllFiles", "AppBundles", "FilesAndFolders", "Automation", "other"} {
		err := OpenPrivacy(context.Background(), func(ctx context.Context, name string, args ...string) ([]byte, error) {
			calls++
			if name != "open" || len(args) != 1 || args[0] != "x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?Privacy_"+panel {
				t.Fatalf("%s %v", name, args)
			}
			return nil, nil
		}, panel)
		if (err != nil) != (panel == "other") {
			t.Fatal(panel, err)
		}
	}
	if calls != 4 {
		t.Fatal(calls)
	}
}
func TestPermissionFolderProbe(t *testing.T) {
	dir := t.TempDir()
	if err := CheckFolder(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if CheckFolder(filepath.Join(dir, "alias")) == nil {
		t.Fatal("followed redirected folder")
	}
}
