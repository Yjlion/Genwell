// Package window opens Genwell's own window: a browser already on the PC, in
// app mode, without tabs or an address bar.
package window

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Open shows url. profile is a folder for the window's own browser profile.
// exited is closed if the window's process ends; nil if that cannot be known.
func Open(url, profile string) (exited <-chan struct{}, err error) {
	if b := find(); b != "" {
		args := []string{"--app=" + url, "--user-data-dir=" + usable(profile), "--window-size=1360,900",
			"--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync",
			"--disable-background-networking", "--disable-component-update", "--disk-cache-size=52428800",
			// Leaves video memory to the image model.
			"--disable-gpu"}
		if runtime.GOOS == "linux" && os.Geteuid() == 0 {
			args = append(args, "--no-sandbox")
		}
		cmd := exec.Command(b, args...)
		if err := cmd.Start(); err == nil {
			ch := make(chan struct{})
			go func() { _ = cmd.Wait(); close(ch) }()
			return ch, nil
		}
	}
	return nil, OpenTab(url)
}

// usable returns profile if the disk supports what the browser needs. On
// Linux, Chromium locks its profile with a symlink, which FAT and exFAT USB
// disks cannot store.
func usable(profile string) string {
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return fallback()
	}
	if runtime.GOOS != "linux" {
		return profile
	}
	probe := filepath.Join(profile, ".genwell-link")
	_ = os.Remove(probe)
	if os.Symlink("x", probe) != nil {
		return fallback()
	}
	_ = os.Remove(probe)
	return profile
}

func fallback() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "Genwell", "window")
}
