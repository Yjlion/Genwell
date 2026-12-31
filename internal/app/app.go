// Package app is Genwell's core: the connection, the queue and the library.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/backend"
	"github.com/yjlion/genwell/internal/backend/cloud"
	"github.com/yjlion/genwell/internal/backend/horde"
	"github.com/yjlion/genwell/internal/backend/kobold"
	"github.com/yjlion/genwell/internal/cards"
	"github.com/yjlion/genwell/internal/library"
	"github.com/yjlion/genwell/internal/models"
	"github.com/yjlion/genwell/internal/store"
	"github.com/yjlion/genwell/internal/trash"
)

const DefaultURL = "http://127.0.0.1:5001"
const hordeURL = "https://lite.koboldai.net/"

// Prefs is what is remembered between runs (settings.json).
type Prefs struct {
	URL           string            `json:"url"`
	Password      string            `json:"password,omitempty"`      // only if Remember
	AdminPassword string            `json:"adminPassword,omitempty"` // only if Remember
	Remember      bool              `json:"remember"`
	Recent        []string          `json:"recent"`
	HordeOK       bool              `json:"hordeOK"` // privacy notice accepted
	HordeModel    string            `json:"hordeModel,omitempty"`
	HordeText     string            `json:"hordeText,omitempty"`
	AutoCheck     bool              `json:"autoCheck"`
	AutoFix       bool              `json:"autoFix"`
	OpenTab       bool              `json:"openTab,omitempty"`     // a browser tab instead of a window
	RightAway     bool              `json:"rightAway,omitempty"`   // generate a plan without showing it first
	QuitOnClose   bool              `json:"quitOnClose,omitempty"` // instead of staying in the tray
	Models        map[string]Choice `json:"models"`
	Draw          string            `json:"draw,omitempty"`   // paid service that draws, instead of URL
	Think         string            `json:"think,omitempty"`  // paid service that writes and checks; empty = whatever draws
	Speech        string            `json:"speech,omitempty"` // service that reads aloud and takes dictation; empty = koboldcpp
	Services      map[string]Saved  `json:"services,omitempty"`
	Theme         string            `json:"theme,omitempty"`     // light or dark; empty = like the system
	ShowAdult     bool              `json:"showAdult,omitempty"` // list uncensored models too
	App           string            `json:"app,omitempty"`       // the one used last
	Me            Me                `json:"me"`
	Personas      []Persona         `json:"personas,omitempty"` // besides Me
	Limit         float64           `json:"limit,omitempty"`    // dollars a day, 0 = none
}

// Choice is what a person decided about one image model.
type Choice struct {
	Family   string          `json:"family,omitempty"` // empty = detect
	Fast     bool            `json:"fast,omitempty"`
	Override models.Override `json:"override"`
}

// Conn is the state of the connection, as shown in the window.
type Conn struct {
	Status    string           `json:"status"` // connecting, loading, online, offline, password, error
	URL       string           `json:"url"`
	Service   string           `json:"service,omitempty"` // paid service that draws, instead of URL
	Thinker   *Thinker         `json:"thinker,omitempty"`
	Speaker   *Speaker         `json:"speaker,omitempty"`
	Error     string           `json:"error,omitempty"`
	Caps      backend.Caps     `json:"caps"`
	Detection models.Detection `json:"detection"`
	Profile   models.Profile   `json:"profile"`
	Auto      models.Settings  `json:"auto"`   // what Genwell would choose
	Active    models.Settings  `json:"active"` // with the person's overrides
	Override  models.Override  `json:"override"`
	Why       string           `json:"why"`
	Negative  string           `json:"negative"` // default negative prompt
	UsesNeg   bool             `json:"usesNegative"`
	AskKind   bool             `json:"askKind"` // the model could not be recognised
}

type App struct {
	Version  string
	DataDir  string
	DataNote string
	Lib      *library.Library
	people   *store.Store[cards.Character]
	chats    *store.Store[Chat]
	comics   *store.Store[Comic]
	trash    *trash.Trash

	mu            sync.Mutex
	prefs         Prefs
	password      string
	adminPassword string
	loading       loading
	draft         json.RawMessage // the unfinished form, in the window's own format
	tray          bool            // there is a tray icon
	b             backend.Backend
	thinker       ai.Streamer                 // nil = b
	speaker       *speaker                    // nil = b
	costs         map[string]map[string]Spent // by day and service
	collections   []Collection                // sorted by name
	costMu        sync.Mutex                  // one write of costs.json at a time
	keys          map[string]string           // of paid services
	caps          backend.Caps                // what b itself can do
	conn          Conn
	jobs          []*job
	done          []doneView // the latest jobs that are over, oldest first
	seq           int64
	wake          [lanes]chan struct{}
	working       [lanes]bool
	queueTimer    *time.Timer // set while the queue has changes to save
	queueShut     bool
	allGates      map[string]*gate              // by computer or service
	replies       map[string]*reply             // being written, by chat
	recalls       map[string]context.CancelFunc // chats being summarised
	matching      sync.Mutex                    // held while a voice is chosen for a character
	pages         map[string][][]byte           // of comics being exported
	subs          map[chan []byte]bool
	ctx           context.Context
	stop          context.CancelFunc
	wg            sync.WaitGroup

	// NewHorde can be replaced in tests.
	NewHorde func(key, model string) *horde.Client
	// NewCloud can be replaced in tests.
	NewCloud func(cloud.Service, cloud.Config) *cloud.Client
	// ProbeEvery is how often the connection is checked.
	ProbeEvery time.Duration
}

func New(dataDir, version string) (*App, error) {
	bin, err := trash.Open(dataDir) // first, because it may have files to move
	if err != nil {
		return nil, err
	}
	lib, err := library.Open(filepath.Join(dataDir, "images"))
	if err != nil {
		return nil, err
	}
	people, err := store.Open[cards.Character](filepath.Join(dataDir, "characters"))
	if err != nil {
		return nil, err
	}
	chats, err := store.Open[Chat](filepath.Join(dataDir, "chats"))
	if err != nil {
		return nil, err
	}
	comics, err := store.Open[Comic](filepath.Join(dataDir, "comics"))
	if err != nil {
		return nil, err
	}
	a := &App{Version: version, DataDir: dataDir, Lib: lib, people: people, chats: chats, comics: comics, trash: bin,
		replies: map[string]*reply{}, recalls: map[string]context.CancelFunc{}, pages: map[string][][]byte{}, allGates: map[string]*gate{}, subs: map[chan []byte]bool{},
		NewHorde: horde.New, NewCloud: cloud.New, ProbeEvery: 4 * time.Second, keys: map[string]string{},
		prefs: Prefs{URL: DefaultURL, AutoCheck: true, Models: map[string]Choice{}}}
	for i := range a.wake {
		a.wake[i] = make(chan struct{}, 1)
	}
	if b, err := os.ReadFile(a.prefsFile()); err == nil {
		_ = json.Unmarshal(b, &a.prefs)
		_ = os.Chmod(a.prefsFile(), 0o600) // older versions let others read it
	}
	if b, err := os.ReadFile(a.draftFile()); err == nil && json.Valid(b) {
		a.draft = b
	}
	if a.prefs.Models == nil {
		a.prefs.Models = map[string]Choice{}
	}
	if a.prefs.Services == nil {
		a.prefs.Services = map[string]Saved{}
	}
	for id, s := range a.prefs.Services {
		a.keys[id] = s.Key
	}
	a.password, a.adminPassword = a.prefs.Password, a.prefs.AdminPassword
	left, _ := filepath.Glob(filepath.Join(dataDir, "restore-*.tmp")) // if Genwell was stopped while restoring
	for _, f := range left {
		_ = os.Remove(f)
	}
	a.loadCosts()
	a.loadCollections()
	a.loadQueue()
	a.ctx, a.stop = context.WithCancel(context.Background())
	return a, nil
}

func (a *App) prefsFile() string { return filepath.Join(a.DataDir, "settings.json") }

func (a *App) draftFile() string { return filepath.Join(a.DataDir, "draft.json") }

// SaveDraft keeps what is in the form for the next start.
func (a *App) SaveDraft(d json.RawMessage) error {
	if len(d) > 1<<20 {
		return errors.New("that is too much text to keep")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.draft = d
	return library.WriteFile(a.draftFile(), d, 0o600)
}

// savePrefs must be called with a.mu held.
func (a *App) savePrefs() {
	b, _ := json.MarshalIndent(a.prefs, "", "  ")
	_ = library.WriteFile(a.prefsFile(), b, 0o600) // it may hold a password
}

// Start connects to the last server and begins working through the queue.
func (a *App) Start() {
	a.mu.Lock()
	a.conn = Conn{Status: "connecting", URL: a.prefs.URL}
	t, err := backend.ParseAddress(a.prefs.URL)
	if err == nil {
		if t.Horde && !a.prefs.HordeOK {
			t = backend.Target{URLs: []string{DefaultURL}}
			a.conn.URL = DefaultURL
		}
		a.b = a.makeBackend(t, 0)
	}
	if c := a.client(a.prefs.Draw); c != nil {
		a.b, a.conn = c, Conn{Status: "connecting", Service: a.prefs.Draw}
	} else {
		a.prefs.Draw = ""
	}
	a.useThinker(nil, backend.Caps{})
	a.useSpeaker(nil, nil)
	a.mu.Unlock()
	a.look()
	a.wg.Add(1 + lanes)
	go a.monitor()
	for i := range lanes {
		go a.work(i)
	}
}

// Close stops everything, telling the server to stop drawing too.
func (a *App) Close() {
	a.stop()
	done := make(chan struct{})
	go func() { a.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.queueShut {
		a.saveQueue()
		a.queueShut = true
	}
}

func (a *App) makeBackend(t backend.Target, i int) backend.Backend {
	if t.Horde {
		h := a.NewHorde(a.password, a.prefs.HordeModel)
		h.Text = a.prefs.HordeText
		return h
	}
	return kobold.New(t.URLs[i], a.password)
}

func (a *App) monitor() {
	defer a.wg.Done()
	misses, looked, swept, asked, day := 0, time.Now(), time.Time{}, time.Now(), today()
	for {
		if time.Since(swept) > 24*time.Hour {
			swept = time.Now()
			a.sweep()
		}
		if time.Since(looked) > a.lookNext() {
			looked = time.Now()
			a.look()
		}
		if day != today() { // the daily limit begins anew
			day = today()
			a.mu.Lock()
			a.emit("costs", a.costsView())
			a.mu.Unlock()
			a.poke()
		}
		if time.Since(asked) > 30*time.Second {
			asked = time.Now()
			a.lookAtOwn()
		}
		a.mu.Lock()
		b, status, kind, idle := a.b, a.conn.Status, a.conn.Caps.Kind, a.gates().draw.idle()
		a.mu.Unlock()
		// koboldcpp answers while busy, but there is no need to bother it.
		if b != nil && status != "password" && (status != "online" || idle) {
			caps, err := b.Probe(a.ctx)
			if errors.Is(err, backend.ErrOffline) && status == "online" && misses < 1 {
				misses++ // forgive one hiccup
			} else {
				misses = 0
				a.setConn(b, caps, err)
			}
		}
		wait := a.ProbeEvery
		if _, paid := b.(*cloud.Client); kind == "horde" || (paid && status == "online") {
			wait *= 15
		} else if paid {
			wait *= 5
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// setConn records a probe result, unless the server was changed meanwhile.
func (a *App) setConn(b backend.Backend, caps backend.Caps, err error) {
	if a.ctx.Err() != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.b != b {
		return
	}
	raw := caps
	caps = a.overlay(caps)
	if a.conn.Status == "loading" && a.loading.wait(a.conn.Caps, caps, err) {
		return
	}
	before, _ := json.Marshal(a.conn)
	switch {
	case err == nil:
		a.caps = raw
		a.conn.Status, a.conn.Error = "online", ""
		if caps.ImageModel != a.conn.Caps.ImageModel || caps.ModelPath != a.conn.Caps.ModelPath || a.conn.Detection.Family == "" {
			a.conn.Caps = caps
			a.describe(true)
		} else {
			a.conn.Caps = caps
			a.describe(false)
		}
	case errors.Is(err, backend.ErrOffline):
		a.conn.Status, a.conn.Error = "offline", ""
	case errors.Is(err, backend.ErrPassword):
		a.conn.Status, a.conn.Error = "password", err.Error()
	default:
		a.conn.Status, a.conn.Error = "error", err.Error()
	}
	if after, _ := json.Marshal(a.conn); string(after) != string(before) {
		a.emit("conn", a.conn)
	}
	a.poke()
}

// describe works out the profile and settings for the current model.
func (a *App) describe(detect bool) {
	c := &a.conn
	choice := a.prefs.Models[c.Caps.ImageModel]
	switch {
	case c.Service != "":
		c.Detection = models.Detection{Family: "cloud", Source: "service"}
		choice.Override = models.Override{Side: choice.Override.Side} // the rest is up to the service
	case choice.Family != "":
		c.Detection = models.Detection{Family: choice.Family, Fast: choice.Fast, Source: "saved", Steps: models.DetectName(c.Caps.ImageModel).Steps}
	case detect || c.Detection.Source == "saved":
		path := c.Caps.ModelPath
		if !backend.IsLoopback(c.URL) {
			path = "" // a path on someone else's PC means nothing here
		}
		c.Detection = models.Detect(c.Caps.ImageModel, path)
	}
	c.Profile = models.Get(c.Detection.Family, c.Detection.Fast, c.Detection.Steps)
	if c.Service != "" {
		c.Profile = models.Cloud(c.server())
		c.Profile.Edits, c.Profile.WordsOnly = !c.Caps.WordsOnly, c.Caps.WordsOnly
	}
	c.Override = choice.Override
	c.Auto = models.Resolve(c.Profile, models.Override{}, c.Caps, "square")
	c.Active = models.Resolve(c.Profile, choice.Override, c.Caps, "square")
	c.Profile.CFG = c.Active.CFG // whether negatives work depends on the real value
	c.Why = c.Profile.Why()
	c.UsesNeg = models.UsesNegative(c.Active.CFG)
	c.Negative = ""
	if c.UsesNeg {
		c.Negative = c.Profile.Negative
	}
	c.AskKind = c.Caps.Image && c.Detection.Source == "unknown"
}

// ErrHordeConsent asks the window to show the privacy notice.
var ErrHordeConsent = errors.New("horde-consent")

type ConnectRequest struct {
	URL      string `json:"url"`
	Password string `json:"password"`
	// KeepPassword reuses the stored password, which the window never sees.
	KeepPassword bool   `json:"keepPassword"`
	Remember     bool   `json:"remember"`
	Consent      bool   `json:"consent"`
	HordeModel   string `json:"hordeModel"`
	HordeText    string `json:"hordeText"`
}

// Connect switches to another server.
func (a *App) Connect(ctx context.Context, r ConnectRequest) error {
	t, err := backend.ParseAddress(r.URL)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if t.Horde && !a.prefs.HordeOK && !r.Consent {
		a.mu.Unlock()
		return ErrHordeConsent
	}
	oldPassword, oldModel, oldText := a.password, a.prefs.HordeModel, a.prefs.HordeText
	online := a.conn.Status == "online"
	if !r.KeepPassword {
		a.password = r.Password
		if t.Password != "" {
			a.password = t.Password
		}
	}
	if t.Horde && r.HordeModel != "" {
		a.prefs.HordeModel = r.HordeModel
	}
	if t.Horde && r.HordeText != "" {
		a.prefs.HordeText = r.HordeText
	}
	tries := len(t.URLs)
	if t.Horde {
		tries = 1
	}
	var cands []backend.Backend
	for i := 0; i < tries; i++ {
		cands = append(cands, a.makeBackend(t, i))
	}
	a.mu.Unlock()

	var best error
	for i, b := range cands {
		caps, err := b.Probe(ctx)
		if err == nil {
			a.adopt(b, t, i, r)
			a.setConn(b, caps, nil)
			return nil
		}
		// The most informative failure wins.
		if best == nil || errors.Is(err, backend.ErrPassword) || (errors.Is(best, backend.ErrOffline) && !errors.Is(err, backend.ErrOffline)) {
			best = err
		}
	}
	if !online && errors.Is(best, backend.ErrOffline) {
		// Keep trying: koboldcpp may simply not have been started yet.
		a.adopt(cands[0], t, 0, r)
		a.setConn(cands[0], backend.Caps{}, best)
		return best
	}
	a.mu.Lock()
	a.password, a.prefs.HordeModel, a.prefs.HordeText = oldPassword, oldModel, oldText
	a.mu.Unlock()
	return best
}

func (a *App) adopt(b backend.Backend, t backend.Target, i int, r ConnectRequest) {
	url := hordeURL
	if !t.Horde {
		url = t.URLs[i]
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if url != a.conn.URL {
		a.adminPassword, a.prefs.AdminPassword = "", "" // it belongs to the other server
		a.cancelLocked(func(j *job) bool { return j.Status != "paused" })
	}
	before := a.checker()
	a.b = b
	a.conn = Conn{Status: "connecting", URL: url, Thinker: a.conn.Thinker, Speaker: a.conn.Speaker}
	a.prefs.URL, a.prefs.Draw = url, ""
	a.checkerChanged(before)
	a.prefs.HordeOK = a.prefs.HordeOK || (t.Horde && r.Consent)
	a.prefs.Remember = r.Remember
	a.prefs.Password = ""
	if r.Remember {
		a.prefs.Password = a.password
	}
	a.keepAdminPassword()
	recent := []string{url}
	for _, u := range a.prefs.Recent {
		if u != url && len(recent) < 6 {
			recent = append(recent, u)
		}
	}
	a.prefs.Recent = recent
	a.savePrefs()
	a.emit("prefs", a.publicPrefs())
}

// SetModel stores what the person decided about the current model.
func (a *App) SetModel(c Choice) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn.Caps.ImageModel == "" {
		return
	}
	a.prefs.Models[a.conn.Caps.ImageModel] = c
	a.savePrefs()
	a.describe(false)
	a.emit("conn", a.conn)
}

// SetAuto stores the checking switches.
func (a *App) SetAuto(check, fix bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prefs.AutoCheck, a.prefs.AutoFix = check, fix && check
	a.savePrefs()
	a.emit("prefs", a.publicPrefs())
}

// Options are switches that only change how Genwell itself behaves. Nil means
// unchanged.
type Options struct {
	OpenTab     *bool      `json:"openTab"`
	RightAway   *bool      `json:"rightAway"`
	QuitOnClose *bool      `json:"quitOnClose"`
	App         *string    `json:"app"`
	Me          *Me        `json:"me"`
	Personas    *[]Persona `json:"personas"`
	Theme       *string    `json:"theme"`
	ShowAdult   *bool      `json:"showAdult"`
	Limit       *float64   `json:"limit"`
}

// SetOptions stores them.
func (a *App) SetOptions(o Options) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if o.OpenTab != nil {
		a.prefs.OpenTab = *o.OpenTab
	}
	if o.RightAway != nil {
		a.prefs.RightAway = *o.RightAway
	}
	if o.QuitOnClose != nil {
		a.prefs.QuitOnClose = *o.QuitOnClose
	}
	if o.App != nil {
		a.prefs.App = *o.App
	}
	if o.Me != nil {
		a.prefs.Me = *o.Me
	}
	if o.Personas != nil {
		a.prefs.Personas = slices.Clone(*o.Personas)
		for i := range a.prefs.Personas {
			if p := &a.prefs.Personas[i]; p.ID == "" {
				p.ID = library.NewID()
			}
		}
	}
	if o.Theme != nil && (*o.Theme == "" || *o.Theme == "light" || *o.Theme == "dark") {
		a.prefs.Theme = *o.Theme
	}
	if o.ShowAdult != nil {
		a.prefs.ShowAdult = *o.ShowAdult
	}
	if o.Limit != nil {
		a.prefs.Limit = max(0, *o.Limit)
		a.emit("costs", a.costsView())
		a.poke()
	}
	a.savePrefs()
	a.emit("prefs", a.publicPrefs())
}

// OpensTab reports whether the person prefers a browser tab.
func (a *App) OpensTab() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.prefs.OpenTab
}

// SetTray records that Genwell has an icon in the system tray.
func (a *App) SetTray() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tray = true
}

// InTray reports whether there is a tray icon.
func (a *App) InTray() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tray
}

// StaysOpen reports whether to keep running without a window. Without a tray
// icon there would be no way to see that.
func (a *App) StaysOpen() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tray && !a.prefs.QuitOnClose
}

type publicPrefs struct {
	URL         string          `json:"url"` // the last server that was not a paid service
	Recent      []string        `json:"recent"`
	Remember    bool            `json:"remember"`
	HasPassword bool            `json:"hasPassword"`
	HordeOK     bool            `json:"hordeOK"`
	AutoCheck   bool            `json:"autoCheck"`
	AutoFix     bool            `json:"autoFix"`
	OpenTab     bool            `json:"openTab"`
	RightAway   bool            `json:"rightAway"`
	QuitOnClose bool            `json:"quitOnClose"`
	Services    []publicService `json:"services"`
	App         string          `json:"app"`
	Me          Me              `json:"me"`
	Personas    []Persona       `json:"personas"`
	Theme       string          `json:"theme"`
	ShowAdult   bool            `json:"showAdult"`
}

func (a *App) publicPrefs() publicPrefs {
	return publicPrefs{a.prefs.URL, append([]string{}, a.prefs.Recent...), a.prefs.Remember, a.password != "", a.prefs.HordeOK, a.prefs.AutoCheck, a.prefs.AutoFix, a.prefs.OpenTab, a.prefs.RightAway, a.prefs.QuitOnClose, a.publicServices(), a.prefs.App, a.prefs.Me, append([]Persona{}, a.prefs.Personas...), a.prefs.Theme, a.prefs.ShowAdult}
}

// Subscribe returns a stream of events, starting with the full state.
func (a *App) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 256)
	a.mu.Lock()
	defer a.mu.Unlock()
	ch <- event("state", a.state())
	a.subs[ch] = true
	return ch, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.subs[ch] {
			delete(a.subs, ch)
			close(ch)
		}
	}
}

// state is everything the window shows. It must be called with a.mu held.
func (a *App) state() map[string]any {
	views := make([]jobView, 0, len(a.jobs))
	for _, j := range a.jobs {
		views = append(views, j.jobView)
	}
	return map[string]any{
		"version": a.Version, "dataDir": a.DataDir, "dataNote": a.DataNote, "families": models.All(),
		"conn": a.conn, "prefs": a.publicPrefs(), "jobs": views, "done": append([]doneView{}, a.done...), "images": a.Lib.List(), "draft": a.draft, "tray": a.tray,
		"characters": a.characters(), "chats": a.chatList(), "comics": a.comicList(), "replies": a.replyViews(), "trash": a.trashList(), "costs": a.costsView(), "collections": slices.Clone(a.collections),
	}
}

func event(kind string, data any) []byte {
	b, _ := json.Marshal(map[string]any{"type": kind, "data": data})
	return b
}

// emit must be called with a.mu held.
func (a *App) emit(kind string, data any) {
	msg := event(kind, data)
	for ch := range a.subs {
		select {
		case ch <- msg:
		default: // hopelessly behind: drop it, the window reconnects and catches up
			delete(a.subs, ch)
			close(ch)
		}
	}
}

// Favourite marks pictures, or removes the mark.
func (a *App) Favourite(ids []string, on bool) {
	changed := []library.Image{}
	// Held throughout, so a check finishing now cannot be announced before an
	// older copy of the same picture.
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, id := range ids {
		if im, ok := a.Lib.SetFavourite(id, on); ok {
			changed = append(changed, im)
		}
	}
	a.emit("images", changed)
}

// online returns the current server and its description, or a helpful error.
func (a *App) online() (backend.Backend, Conn, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn.Status != "online" {
		return nil, a.conn, errors.New("not connected to " + a.conn.server())
	}
	return a.b, a.conn, nil
}

func trim(s string) string { return strings.TrimSpace(s) }
