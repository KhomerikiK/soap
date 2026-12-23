package sys

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
)

// TERM_PROGRAM is a hint. Avoid displaying arbitrary environment values or
// guessing which application owns privacy permissions in a remote session.
func TerminalName(program string) string {
	switch strings.ToLower(program) {
	case "apple_terminal":
		return "Terminal"
	case "iterm.app", "iterm2":
		return "iTerm2"
	case "ghostty":
		return "Ghostty"
	case "warpterminal", "warp":
		return "Warp"
	case "vscode":
		return "Visual Studio Code"
	case "wezterm":
		return "WezTerm"
	case "alacritty":
		return "Alacritty"
	case "kitty":
		return "kitty"
	case "tmux":
		return "tmux (check the host terminal)"
	}
	return "Unknown terminal"
}

// CheckFolder tests directory enumeration, including empty directories.
// Opening a protected directory can trigger macOS consent, so only call
// this from an explicit user action. No names are retained.
func CheckFolder(path string) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func OpenPrivacy(ctx context.Context, run Runner, panel string) error {
	switch panel {
	case "FilesAndFolders", "AllFiles", "AppBundles", "Automation":
		_, err := run(ctx, "open", "x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?Privacy_"+panel)
		return err
	default:
		return fmt.Errorf("unknown privacy panel %q", panel)
	}
}
