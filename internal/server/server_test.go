package server

import (
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/yjlion/genwell/internal/app"
)

func TestOnlyOurWindowGetsIn(t *testing.T) {
	a, err := app.New(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{App: a, Token: NewToken(), UI: fstest.MapFS{"index.html": {Data: []byte("hello")}}}
	url, h, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	base := "http://" + s.Addr()
	do := func(c *http.Client, method, u string, head map[string]string) int {
		req, _ := http.NewRequest(method, u, strings.NewReader("{}"))
		for k, v := range head {
			if k == "Host" {
				req.Host = v
			}
			req.Header.Set(k, v)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}
	json := map[string]string{"Content-Type": "application/json"}
	stranger := &http.Client{}
	if c := do(stranger, "GET", base+"/", nil); c != 401 {
		t.Error("no token:", c)
	}
	if c := do(stranger, "GET", base+"/?t=wrong", nil); c != 401 {
		t.Error("wrong token:", c)
	}
	jar, _ := cookiejar.New(nil)
	ours := &http.Client{Jar: jar}
	if c := do(ours, "GET", url, nil); c != 200 {
		t.Error("our window:", c)
	}
	if c := do(ours, "POST", base+"/api/cancel", json); c != 200 {
		t.Error("our request:", c)
	}
	if c := do(ours, "POST", base+"/api/cancel", map[string]string{"Content-Type": "application/json", "Origin": "https://evil.example"}); c != 403 {
		t.Error("foreign origin:", c)
	}
	if c := do(ours, "POST", base+"/api/cancel", map[string]string{"Content-Type": "text/plain"}); c != 415 {
		t.Error("form post:", c)
	}
	if c := do(ours, "GET", base+"/", map[string]string{"Host": "evil.example"}); c != 403 {
		t.Error("rebinding:", c)
	}
}

func TestPortAndTokenAreKept(t *testing.T) {
	a, err := app.New(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "access.key")
	first := &Server{App: a, Token: KeptToken(file)}
	_, h, err := first.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	_, text, _ := net.SplitHostPort(first.Addr())
	port, _ := strconv.Atoi(text)

	second := &Server{App: a, Token: KeptToken(file)}
	if second.Token != first.Token {
		t.Error("a bookmark would stop working after a restart")
	}
	if _, _, err := second.Listen(port); err == nil {
		t.Error("a port chosen by the person must not be swapped for another")
	}
	_, h2, err := second.ListenUsual(port)
	if err != nil {
		t.Fatal(err)
	}
	defer h2.Close()
	if second.Addr() == first.Addr() {
		t.Error("two programs on one port")
	}
	_ = os.WriteFile(file, []byte("short"), 0o600)
	if tok := KeptToken(file); len(tok) != 48 || tok != KeptToken(file) {
		t.Error("a damaged key should be replaced")
	}
}

func TestFilesAreNeverShown(t *testing.T) {
	w := httptest.NewRecorder()
	download(w, []byte("<script>"), `Ünsafe "page".html`, "application/octet-stream")
	if how := w.Header().Get("Content-Disposition"); !strings.HasPrefix(how, "attachment; filename") || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Error(w.Header())
	}
}

// Windows can call scripts plain text, and a browser then refuses to run them.
func TestScriptsAreScripts(t *testing.T) {
	for _, ext := range []string{".js", ".mjs"} {
		was := mime.TypeByExtension(ext)
		if err := mime.AddExtensionType(ext, "text/plain"); err != nil {
			t.Fatal(err)
		}
		if was != "" {
			t.Cleanup(func() { _ = mime.AddExtensionType(ext, was) })
		}
	}
	a, err := app.New(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{App: a, Token: NewToken(), UI: fstest.MapFS{"index.html": {Data: []byte("hello")}, "a.js": {Data: []byte("1")}, "b.mjs": {Data: []byte("1")}}}
	url, h, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	for _, x := range [][2]string{{url, "text/html"}, {"http://" + s.Addr() + "/a.js", "text/javascript"}, {"http://" + s.Addr() + "/b.mjs", "text/javascript"}} {
		res, err := c.Get(x[0])
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("Content-Type"); res.StatusCode != 200 || !strings.HasPrefix(got, x[1]) {
			t.Error(res.Request.URL.Path, res.StatusCode, got)
		}
	}
}
