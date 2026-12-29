package kobold

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/fakekobold"
)

// "Busy" and "no such model" look the same. Only the first is worth waiting for.
func TestBusyOrMissing(t *testing.T) {
	fake := fakekobold.New(fakekobold.Options{NoVoice: true})
	busy := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if busy > 0 && r.URL.Path == "/api/extra/tts" {
			busy--
			w.WriteHeader(503)
			return
		}
		fake.ServeHTTP(w, r)
	}))
	defer ts.Close()
	c := New(ts.URL, "")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := time.Now()
	_, err := c.Speak(ctx, "Hello", "")
	_, err2 := c.Transcribe(ctx, fakekobold.Sound(time.Second))
	for _, err := range []error{err, err2} {
		if err == nil || !strings.Contains(err.Error(), "no longer has a model") {
			t.Error(err)
		}
	}
	if d := time.Since(start); d > time.Second {
		t.Error("it waited", d)
	}
	fake.SetOptions(func(o *fakekobold.Options) { o.NoVoice = false })
	busy = 1
	if b, err := c.Speak(ctx, "Hello", ""); err != nil || len(b) < 100 {
		t.Error(len(b), err)
	}
}
