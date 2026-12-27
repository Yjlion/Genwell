package window

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

func find() string {
	if b := os.Getenv("GENWELL_BROWSER"); b != "" {
		return b
	}
	for _, app := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`} {
		for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			if root := os.Getenv(env); root != "" {
				p := filepath.Join(root, app)
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
	}
	return ""
}

// OpenTab shows url in the default browser.
func OpenTab(url string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, err := syscall.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	const showNormal = 1
	code, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, showNormal)
	if code <= 32 { // ShellExecuteW's way of reporting an error
		return fmt.Errorf("Windows could not open the default browser (error %d)", code)
	}
	return nil
}

// Focus brings Genwell's own window to the front, if it is open. A browser tab
// has a longer title, so it is never found.
func Focus() bool {
	class, _ := syscall.UTF16PtrFromString("Chrome_WidgetWin_1")
	title, _ := syscall.UTF16PtrFromString("Genwell")
	user32 := syscall.NewLazyDLL("user32.dll")
	w, _, _ := user32.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	if w == 0 {
		return false
	}
	if small, _, _ := user32.NewProc("IsIconic").Call(w); small != 0 {
		const restore = 9
		_, _, _ = user32.NewProc("ShowWindow").Call(w, restore)
	}
	ok, _, _ := user32.NewProc("SetForegroundWindow").Call(w)
	return ok != 0
}

// Reveal opens Explorer at a file or folder.
func Reveal(path string) error {
	cmd := exec.Command("explorer.exe")
	line := `explorer.exe "` + path + `"`
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		line = `explorer.exe /select,"` + path + `"`
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line} // Explorer has its own quoting rules
	return cmd.Start()
}

// Fatal reports a problem that prevents starting.
func Fatal(msg string) {
	text, _ := syscall.UTF16PtrFromString(msg)
	title, _ := syscall.UTF16PtrFromString("Genwell")
	const iconError = 0x10
	_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), iconError)
}
