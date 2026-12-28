// Genwell: a simple desktop app for making pictures, characters, chats and comics with
// your own AI models.
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/yjlion/genwell/internal/app"
	"github.com/yjlion/genwell/internal/server"
	"github.com/yjlion/genwell/internal/tray"
	"github.com/yjlion/genwell/internal/window"
)

//go:embed all:web/dist
var ui embed.FS

//go:embed winres/icon.png
var icon []byte

var version = "dev"

func main() {
	if err := run(); err != nil {
		window.Fatal(err.Error())
		os.Exit(1)
	}
}

func run() error {
	data := flag.String("data", "", "folder for pictures and settings (default: genwell-data next to the program)")
	noWindow := flag.Bool("no-window", false, "do not open a window; print the address instead")
	port := flag.Int("port", 0, fmt.Sprintf("local port (default: %d, or the next free one)", server.UsualPort))
	showVersion := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return nil
	}

	dir, note, err := dataDir(*data)
	if err != nil {
		return err
	}
	instance := filepath.Join(dir, "running.json")
	if !*noWindow && alreadyRunning(instance) {
		return nil
	}

	a, err := app.New(dir, version)
	if err != nil {
		return fmt.Errorf("the data folder %s could not be used: %w", dir, err)
	}
	a.DataNote = note
	files, err := fs.Sub(ui, "web/dist")
	if err != nil {
		return err
	}
	profile := filepath.Join(dir, "window")
	s := &server.Server{App: a, Token: server.KeptToken(filepath.Join(dir, "access.key")), UI: files, Reveal: window.Reveal}
	open := func(u string) (<-chan struct{}, error) {
		if a.OpensTab() {
			return nil, window.OpenTab(u)
		}
		return window.Open(u, profile)
	}
	s.Open = func(u string) error { _, err := open(u); return err }
	var addr string
	var h *http.Server
	if *port != 0 {
		addr, h, err = s.Listen(*port)
	} else {
		addr, h, err = s.ListenUsual(server.UsualPort)
	}
	if err != nil {
		return fmt.Errorf("Genwell could not open a local port: %w", err)
	}
	b, _ := json.Marshal(running{s.Addr(), s.Token})
	_ = os.WriteFile(instance, b, 0o600)
	a.Start()
	defer func() {
		_ = os.Remove(instance)
		a.Close()
		_ = h.Close()
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	if *noWindow {
		fmt.Println(addr)
		<-quit
		return nil
	}

	show := func() {
		if s.IdleFor() == 0 && !a.OpensTab() && window.Focus() {
			return
		}
		_, _ = open(s.URL())
	}
	leave := make(chan struct{}, 1)
	if stop, err := tray.Start(icon, filepath.Join(dir, "tray.ico"), tray.Actions{
		Open:   show,
		Folder: func() { _ = window.Reveal(a.Lib.Dir) },
		Quit: func() {
			select {
			case leave <- struct{}{}:
			default:
			}
		},
	}); err == nil {
		a.SetTray()
		defer stop()
	}

	exited, err := open(addr)
	if err != nil {
		return fmt.Errorf("no web browser was found to show the window. Install Edge, Chrome or Chromium, or open this address yourself: %s", addr)
	}
	started := time.Now()
	var ended time.Time // when the browser's first process did
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-quit:
			return nil
		case <-leave:
			return nil
		case <-exited:
			exited, ended = nil, time.Now()
		case <-tick.C:
			// Edge often passes the window on to another process, so its end says
			// little. Only if nothing appears for a good while, use a normal tab.
			if !ended.IsZero() && time.Since(ended) > 20*time.Second && !s.Connected.Load() {
				ended = time.Time{}
				_ = window.OpenTab(addr)
			}
			if a.StaysOpen() {
				continue
			}
			// A few seconds' grace, so that reloading does not quit.
			if s.Connected.Load() && s.IdleFor() > 6*time.Second {
				return nil
			}
			if !s.Connected.Load() && time.Since(started) > 3*time.Minute {
				return nil
			}
		}
	}
}

// dataDir prefers a folder next to the program, so that everything moves
// along with a USB disk.
func dataDir(want string) (dir, note string, err error) {
	if want != "" {
		dir, err = filepath.Abs(want)
		if err == nil && !writable(dir) {
			err = fmt.Errorf("the folder %s cannot be written to", dir)
		}
		return dir, "", err
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		dir = filepath.Join(filepath.Dir(exe), "genwell-data")
		if writable(dir) {
			return dir, "", nil
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", "", err
	}
	home := filepath.Join(base, "Genwell")
	if !writable(home) {
		return "", "", fmt.Errorf("neither %s nor %s can be written to", dir, home)
	}
	return home, "The folder Genwell runs from is read-only, so pictures are kept in " + home, nil
}

func writable(dir string) bool {
	if os.MkdirAll(dir, 0o755) != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return false
	}
	_ = f.Close()
	return os.Remove(f.Name()) == nil
}

type running struct{ Addr, Token string }

// alreadyRunning asks an open Genwell for a new window, if there is one.
func alreadyRunning(file string) bool {
	b, err := os.ReadFile(file)
	var r running
	if err != nil || json.Unmarshal(b, &r) != nil || r.Addr == "" {
		return false
	}
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 4 * time.Second}
	res, err := c.Get("http://" + r.Addr + "/?t=" + url.QueryEscape(r.Token))
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	req, _ := http.NewRequestWithContext(context.Background(), "POST", "http://"+r.Addr+"/api/window", bytes.NewReader([]byte("{}")))
	req.Header.Set("Content-Type", "application/json")
	res, err = c.Do(req)
	if err != nil {
		return false
	}
	_ = res.Body.Close()
	return res.StatusCode == http.StatusOK
}
