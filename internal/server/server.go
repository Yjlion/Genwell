// Package server is the bridge between the window and the app core. It only
// listens on this PC, and only answers the window Genwell opened.
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yjlion/genwell/internal/app"
	"github.com/yjlion/genwell/internal/fix"
	"github.com/yjlion/genwell/internal/library"
)

type Server struct {
	App    *app.App
	Token  string
	UI     fs.FS
	Reveal func(path string) error // show a file in the file manager
	Open   func(url string) error  // open another window

	addr      string
	windows   atomic.Int64
	lastSeen  atomic.Int64 // unix nanoseconds
	Connected atomic.Bool  // a window has connected at least once
}

func NewToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// KeptToken returns the token from last time, so that a bookmark or an open
// tab still works after a restart. Without a usable file it makes a new one.
func KeptToken(file string) string {
	if b, err := os.ReadFile(file); err == nil && len(b) == 48 {
		if _, err := hex.DecodeString(string(b)); err == nil {
			return string(b)
		}
	}
	t := NewToken()
	_ = library.WriteFile(file, []byte(t), 0o600)
	return t
}

// UsualPort is used whenever it is free. It is below the ranges that Windows
// and Linux hand out to other programs.
const UsualPort = 28417

// ListenUsual serves on the first free port from first on, or any free one if
// the next 20 are taken too.
func (s *Server) ListenUsual(first int) (string, *http.Server, error) {
	for p := first; p <= first+20; p++ {
		if u, h, err := s.Listen(p); err == nil {
			return u, h, nil
		}
	}
	return s.Listen(0)
}

// Listen starts serving on a local port (0 = any free one) and returns the window's address.
func (s *Server) Listen(port int) (string, *http.Server, error) {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "", nil, err
	}
	s.addr = l.Addr().String()
	h := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = h.Serve(l) }()
	return s.URL(), h, nil
}

// URL opens the window; the token in it is swapped for a cookie at once.
func (s *Server) URL() string { return "http://" + s.addr + "/?t=" + s.Token }

// Addr is host:port.
func (s *Server) Addr() string { return s.addr }

// IdleFor reports how long no window has been open.
func (s *Server) IdleFor() time.Duration {
	if s.windows.Load() > 0 {
		return 0
	}
	return time.Since(time.Unix(0, s.lastSeen.Load()))
}

func (s *Server) cookie() string {
	_, port, _ := net.SplitHostPort(s.addr)
	return "genwell" + port // cookies are shared between ports
}

func (s *Server) match(t string) bool {
	return subtle.ConstantTimeCompare([]byte(t), []byte(s.Token)) == 1
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Checking Host defeats DNS rebinding; checking Origin and the token
	// keeps other web pages out.
	if r.Host != s.addr || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+s.addr) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'")
	if t := r.URL.Query().Get("t"); t != "" && r.URL.Path == "/" && s.match(t) {
		http.SetCookie(w, &http.Cookie{Name: s.cookie(), Value: s.Token, Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie(s.cookie()); err != nil || !s.match(c.Value) {
		http.Error(w, "Please open Genwell by starting the program.", http.StatusUnauthorized)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		s.api(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	// Go asks Windows for the type, and some PCs give one that browsers refuse.
	if strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".mjs") {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
	http.FileServerFS(s.UI).ServeHTTP(w, r)
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/"), "/")
	if r.Method == "GET" {
		switch {
		case parts[0] == "events":
			s.events(w, r)
		case parts[0] == "status":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"windows": s.windows.Load(), "dataDir": s.App.DataDir, "tray": s.App.InTray()})
		case parts[0] == "images" && len(parts) == 3:
			s.picture(w, r, parts[1], parts[2])
		case parts[0] == "trash" && len(parts) == 2:
			b, err := s.App.TrashThumb(parts[1])
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(b)
		case parts[0] == "chats" && len(parts) == 2:
			c, err := s.App.Chat(parts[1])
			answer(w, c, err)
		case parts[0] == "chats" && len(parts) == 3 && parts[2] == "export":
			text, name, err := s.App.ExportChat(parts[1])
			if err != nil {
				answer(w, nil, err)
				return
			}
			download(w, []byte(text), name, "text/markdown; charset=utf-8")
		case parts[0] == "files" && len(parts) == 3:
			b, name, err := s.App.File(parts[1], parts[2])
			switch {
			case err != nil:
				answer(w, nil, err)
			case strings.HasSuffix(name, ".wav") && r.URL.Query().Has("play"):
				w.Header().Set("Content-Type", "audio/wav")
				http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
			default:
				download(w, b, name, "application/octet-stream")
			}
		case parts[0] == "search":
			answer(w, map[string]any{"hits": s.App.Search(r.URL.Query().Get("q"))}, nil)
		case parts[0] == "backup":
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", `attachment; filename="genwell-backup-`+time.Now().Format("2006-01-02")+`.zip"`)
			w.Header().Set("Cache-Control", "no-store")
			if err := s.App.Backup(w); err != nil {
				panic(http.ErrAbortHandler) // so that the browser does not take a part for the whole
			}
		case parts[0] == "voices":
			list, err := s.App.Voices(r.Context())
			answer(w, map[string]any{"voices": list}, err)
		case parts[0] == "comics" && len(parts) == 2:
			c, err := s.App.Comic(parts[1])
			answer(w, c, err)
		case parts[0] == "cards" && len(parts) == 3:
			s.card(w, parts[1], parts[2] == "png")
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Neither can this one. A backup is too large to be read into memory.
	if parts[0] == "restore" && r.Header.Get("Content-Type") == "application/zip" {
		out, err := s.App.RestoreBackup(r.Body)
		answer(w, out, err)
		return
	}
	// A JSON content type cannot be sent cross-site without permission.
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	out, err := s.post(r, parts)
	if errors.Is(err, context.Canceled) {
		return
	}
	answer(w, out, err)
}

func answer(w http.ResponseWriter, out any, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		out = map[string]string{"error": err.Error()}
	}
	if out == nil {
		out = struct{}{}
	}
	_ = json.NewEncoder(w).Encode(out)
}

var errUnknown = errors.New("unknown request")

func read[T any](r *http.Request) (v T, err error) {
	if err = json.NewDecoder(r.Body).Decode(&v); err != nil {
		err = errors.New("the request could not be read")
	}
	return
}

func (s *Server) post(r *http.Request, p []string) (any, error) {
	a := s.App
	if p[0] == "images" && len(p) == 3 {
		return nil, s.postImage(r, p[1], p[2])
	}
	switch p[0] {
	case "draw":
		v, err := read[app.DrawRequest](r)
		if err != nil {
			return nil, err
		}
		return nil, a.Draw(v)
	case "characters", "chats", "comics":
		return s.postApps(r, p)
	}
	switch p[0] {
	case "connect":
		v, err := read[app.ConnectRequest](r)
		if err != nil {
			return nil, err
		}
		return nil, a.Connect(r.Context(), v)
	case "cloud", "think", "speech":
		v, err := read[app.CloudRequest](r)
		if err != nil {
			return nil, err
		}
		if p[0] == "cloud" {
			return nil, a.ConnectCloud(r.Context(), v)
		}
		if p[0] == "speech" {
			return nil, a.SetSpeech(r.Context(), v)
		}
		return nil, a.SetThinker(r.Context(), v)
	case "improve":
		v, err := read[struct{ Idea string }](r)
		if err != nil {
			return nil, err
		}
		return a.Improve(r.Context(), v.Idea)
	case "plan":
		v, err := read[struct {
			Mode, Idea, Vary string
			Count            int
		}](r)
		if err != nil {
			return nil, err
		}
		return a.Plan(r.Context(), v.Mode, v.Idea, v.Vary, v.Count)
	case "generate":
		v, err := read[app.GenerateRequest](r)
		if err != nil {
			return nil, err
		}
		batch, err := a.Generate(v)
		return map[string]string{"batch": batch}, err
	case "import":
		v, err := read[struct {
			Name    string
			Picture []byte
		}](r)
		if err != nil {
			return nil, err
		}
		id, err := a.Import(v.Name, v.Picture)
		return map[string]string{"id": id}, err
	case "cancel":
		v, err := read[struct{ Job, Batch string }](r)
		if err != nil {
			return nil, err
		}
		a.Cancel(v.Job, v.Batch)
		return nil, nil
	case "continue":
		a.Continue()
		return nil, nil
	case "discard":
		a.Discard()
		return nil, nil
	case "retry":
		v, err := read[struct{ Job string }](r)
		if err != nil {
			return nil, err
		}
		a.Retry(v.Job)
		return nil, nil
	case "model":
		v, err := read[app.Choice](r)
		if err != nil {
			return nil, err
		}
		a.SetModel(v)
		return nil, nil
	case "auto":
		v, err := read[struct{ Check, Fix bool }](r)
		if err != nil {
			return nil, err
		}
		a.SetAuto(v.Check, v.Fix)
		return nil, nil
	case "delete":
		v, err := read[struct{ IDs []string }](r)
		if err != nil {
			return nil, err
		}
		return binned(a.Delete(v.IDs))
	case "restore-trash", "delete-trash":
		v, err := read[struct{ ID string }](r)
		if err != nil {
			return nil, err
		}
		if p[0] == "restore-trash" {
			return nil, a.Restore(v.ID)
		}
		return nil, a.ThrowAway(v.ID)
	case "empty-trash":
		return nil, a.EmptyTrash()
	case "collection":
		v, err := read[struct {
			ID, Name string
			IDs      []string
			On       bool
		}](r)
		if err != nil {
			return nil, err
		}
		if v.Name != "" {
			if v.ID, err = a.NameCollection(v.ID, v.Name); err != nil {
				return nil, err
			}
		}
		if len(v.IDs) > 0 {
			err = a.Collect(v.ID, v.IDs, v.On)
		}
		return map[string]string{"id": v.ID}, err
	case "delete-collection":
		v, err := read[struct{ ID string }](r)
		if err != nil {
			return nil, err
		}
		return nil, a.DeleteCollection(v.ID)
	case "favourite":
		v, err := read[struct {
			IDs []string
			On  bool
		}](r)
		if err != nil {
			return nil, err
		}
		a.Favourite(v.IDs, v.On)
		return nil, nil
	case "draft":
		v, err := read[json.RawMessage](r)
		if err != nil {
			return nil, err
		}
		return nil, a.SaveDraft(v)
	case "configs":
		v, err := read[struct{ Password string }](r)
		if err != nil {
			return nil, err
		}
		list, err := a.Configs(r.Context(), v.Password)
		return map[string]any{"configs": list}, err
	case "switch":
		v, err := read[struct{ Name string }](r)
		if err != nil {
			return nil, err
		}
		return nil, a.SwitchTo(r.Context(), v.Name)
	case "options":
		v, err := read[app.Options](r)
		if err != nil {
			return nil, err
		}
		a.SetOptions(v)
		return nil, nil
	case "folder":
		return nil, s.Reveal(a.Lib.Dir)
	case "window": // a second start of the program asks for another window
		return nil, s.Open(s.URL())
	}
	return nil, errUnknown
}

func (s *Server) postImage(r *http.Request, id, action string) error {
	a := s.App
	switch action {
	case "check":
		return a.CheckNow(id)
	case "fix":
		v, err := read[fix.Proposal](r)
		if err != nil {
			return err
		}
		return a.Fix(id, v)
	case "edit":
		v, err := read[app.EditRequest](r)
		if err != nil {
			return err
		}
		return a.Edit(id, v)
	case "more":
		v, err := read[struct{ Count int }](r)
		if err != nil {
			return err
		}
		return a.More(id, v.Count)
	case "upscale":
		v, err := read[struct{ Times int }](r)
		if err != nil {
			return err
		}
		return a.Upscale(id, v.Times)
	case "extend":
		v, err := read[app.ExtendRequest](r)
		if err != nil {
			return err
		}
		return a.Extend(id, v)
	case "reveal":
		p, ok := a.Lib.Path(id)
		if !ok {
			return errors.New("that picture no longer exists")
		}
		return s.Reveal(p)
	}
	return errUnknown
}

func (s *Server) picture(w http.ResponseWriter, r *http.Request, id, kind string) {
	get, ct := s.App.Lib.Bytes, "image/png"
	if kind == "thumb" {
		get, ct = s.App.Lib.Thumb, "image/jpeg"
	}
	b, err := get(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// Pictures never change once saved.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ch, leave := s.App.Subscribe()
	defer leave()
	s.windows.Add(1)
	s.Connected.Store(true)
	defer func() { s.lastSeen.Store(time.Now().UnixNano()); s.windows.Add(-1) }()
	beat := time.NewTicker(10 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", msg); err != nil {
				return
			}
		case <-beat.C:
			if _, err := fmt.Fprint(w, ": still here\n\n"); err != nil {
				return
			}
		}
		fl.Flush()
	}
}
