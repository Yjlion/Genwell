package window

import (
	"os"
	"os/exec"
	"path/filepath"
)

func find() string {
	if b := os.Getenv("GENWELL_BROWSER"); b != "" {
		return b
	}
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "brave", "vivaldi"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

// OpenTab shows url in the default browser.
func OpenTab(url string) error { return exec.Command("xdg-open", url).Start() }

// Focus is only needed for the tray icon, which Linux does not have.
func Focus() bool { return false }

// Reveal opens the file manager at a file or folder.
func Reveal(path string) error {
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		path = filepath.Dir(path)
	}
	return exec.Command("xdg-open", path).Start()
}

// Fatal reports a problem that prevents starting.
func Fatal(msg string) {
	_, _ = os.Stderr.WriteString("Genwell: " + msg + "\n")
	if p, err := exec.LookPath("zenity"); err == nil {
		_ = exec.Command(p, "--error", "--title=Genwell", "--no-markup", "--text="+msg).Run()
	}
}
