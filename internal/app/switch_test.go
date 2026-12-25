package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/kobold"
	"github.com/yjlion/genwell/internal/fakekobold"
)

func TestSwitchModels(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := start(t, fakekobold.Options{Configs: map[string]string{"flux.kcpps": "flux1-dev"}, AdminPassword: "boss",
		CleanChecks: true, LoadTime: 300 * time.Millisecond, StepTime: 5 * time.Millisecond}, nil)
	if err := r.Connect(ctx, ConnectRequest{URL: r.url, Remember: true}); err != nil {
		t.Fatal(err)
	}
	for _, pw := range []string{"", "wrong"} {
		if _, err := r.Configs(ctx, pw); !errors.Is(err, kobold.ErrAdminPassword) {
			t.Errorf("password %q: %v", pw, err)
		}
	}
	list, err := r.Configs(ctx, "boss")
	if err != nil || strings.Join(list, " ") != "flux.kcpps initial_model" {
		t.Fatalf("%v %v", list, err)
	}
	if _, err := r.Configs(ctx, ""); err != nil {
		t.Error("the password should be remembered:", err)
	}
	if err := r.SwitchTo(ctx, "missing.kcpps"); err == nil || r.status() != "online" {
		t.Errorf("%v, now %s", err, r.status())
	}
	r.generate(one("a fox"))
	if err := r.SwitchTo(ctx, "flux.kcpps"); err == nil {
		t.Error("waiting pictures would get another model")
	}
	r.wait("picture", func() bool { return r.idle() && r.gate.idle() })
	if err := r.SwitchTo(ctx, "flux.kcpps"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Generate(one("x")); err == nil {
		t.Error("nothing can be made while loading")
	}
	time.Sleep(100 * time.Millisecond) // the old models still answer
	if s := r.status(); s != "loading" {
		t.Errorf("status %s before the restart", s)
	}
	r.wait("the new model", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.conn.Status == "online" })
	if r.conn.Profile.ID != "flux-dev" {
		t.Errorf("%+v", r.conn.Profile)
	}
	// It is only for this server.
	b, _ := os.ReadFile(r.prefsFile())
	if !strings.Contains(string(b), `"adminPassword": "boss"`) {
		t.Errorf("not remembered: %s", b)
	}
	other := start(t, fakekobold.Options{}, nil)
	if err := r.Connect(ctx, ConnectRequest{URL: other.url, Remember: true}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(r.prefsFile()); strings.Contains(string(b), "boss") || r.adminPassword != "" {
		t.Error("the admin password followed to another server")
	}
	if _, err := r.Configs(ctx, ""); err == nil {
		t.Error("this server has no admin mode")
	}
}

func TestLoadingWait(t *testing.T) {
	old, now := backend.Caps{ImageModel: "a"}, time.Now()
	for name, c := range map[string]struct {
		l    loading
		caps backend.Caps
		err  error
		want bool
	}{
		"old models still answer": {loading{begun: now}, old, nil, true},
		"it is away":              {loading{begun: now}, backend.Caps{}, backend.ErrOffline, true},
		"same models, reloaded":   {loading{begun: now, gone: true}, old, nil, false},
		"new model":               {loading{begun: now}, backend.Caps{ImageModel: "b"}, nil, false},
		"never went away":         {loading{begun: now.Add(-loadGrace)}, old, nil, false},
		"it never came back":      {loading{begun: now.Add(-loadLimit), gone: true}, backend.Caps{}, backend.ErrOffline, false},
	} {
		if got := c.l.wait(old, c.caps, c.err); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
