// Genwell: a simple desktop app for making pictures with your own AI models.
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
	"github.com/yjlion/genwell/internal/window"
)

//go:embed all:web/dist
var ui embed.FS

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
	port := flag.Int("port", 0, "local port (default: any free one)")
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
	s := &server.Server{App: a, Token: server.NewToken(), UI: files, Reveal: window.Reveal,
		Open: func(u string) error { _, err := window.Open(u, profile); return err }}
	addr, h, err := s.Listen(*port)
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

	exited, err := window.Open(addr, profile)
	if err != nil {
		return fmt.Errorf("no web browser was found to show the window. Install Edge, Chrome or Chromium, or open this address yourself: %s", addr)
	}
	started, tab := time.Now(), false
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-quit:
			return nil
		case <-exited:
			exited = nil
			// The browser gave up before showing anything: use a normal tab.
			time.Sleep(3 * time.Second)
			if !s.Connected.Load() && !tab {
				tab = true
				_ = window.OpenTab(addr)
			}
		case <-tick.C:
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
