package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yjlion/genwell/internal/fakekobold"
	"github.com/yjlion/genwell/internal/fix"
)

func photo(t *testing.T) Upload {
	t.Helper()
	b, err := fix.PNG(image.NewNRGBA(image.Rect(0, 0, 128, 96)))
	if err != nil {
		t.Fatal(err)
	}
	return Upload{Name: `C:\pics\boat.jpg`, Kind: "picture", Data: b}
}

func sound() Upload {
	return Upload{Name: "memo.m4a", Kind: "sound", Data: fakekobold.Sound(time.Second)}
}

func docx(t *testing.T, xml string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	_, _ = w.Write([]byte(xml))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (r *rig) assistant() string {
	r.t.Helper()
	id, err := r.NewAssistantChat()
	r.must(err)
	return id
}

func (r *rig) ask(id string, q Question) Chat {
	r.t.Helper()
	r.must(r.Ask(id, q))
	r.wait("answer", r.quiet(id))
	return r.read(id)
}

// sent is the latest streamed request.
func (r *rig) sent() string {
	_, chats := r.fake.Requests()
	for i := len(chats) - 1; i >= 0; i-- {
		if chats[i]["stream"] == true {
			b, _ := json.Marshal(chats[i]["messages"])
			return string(b)
		}
	}
	return ""
}

func (r *rig) files(id string) int {
	list, _ := os.ReadDir(r.filesDir(id))
	return len(list)
}

func TestAssistantChat(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id := r.assistant()
	orders := "Answer like a sailor."
	r.must(r.ChangeChat(id, ChatChange{Orders: &orders}))
	c := r.ask(id, Question{Text: "When is\nhigh tide?"})
	if c.Title != "When is high tide?" || len(c.Messages) != 2 || c.Messages[1].Who != Assistant || !strings.Contains(c.Messages[1].text(), "answer **1**") {
		t.Fatalf("%+v", c)
	}
	if !strings.Contains(r.sent(), orders) || strings.Contains(r.sent(), "role-play") {
		t.Error(r.sent())
	}
	r.must(r.Regenerate(id, c.Messages[1].ID))
	r.wait("another", r.quiet(id))
	r.ask(id, Question{Text: "And low tide?"})
	c = r.ask(id, Question{Text: "Thanks", Files: []Upload{{Name: "a.txt", Kind: "file", Data: []byte("x")}, photo(t)}})
	if len(c.Messages) != 6 || len(c.Messages[1].Texts) != 2 {
		t.Fatalf("%+v", c.Messages)
	}
	if r.files(id) != 2 || len(r.Lib.List()) != 1 {
		t.Error("attachments were not kept")
	}
	// Asking again removes what came later, with its files.
	r.must(r.AskAgain(id, c.Messages[0].ID, "When is low tide?"))
	r.wait("answer", r.quiet(id))
	c = r.read(id)
	if len(c.Messages) != 2 || c.Messages[0].text() != "When is low tide?" || r.files(id) != 0 || len(r.Lib.List()) != 0 {
		t.Errorf("%d messages, %d files, %d pictures", len(c.Messages), r.files(id), len(r.Lib.List()))
	}
	if r.AskAgain(id, c.Messages[1].ID, "x") == nil || r.Say(id, "x") == nil || r.DrawScene(id) == nil {
		t.Error("allowed")
	}
	story, _ := r.NewChat([]string{r.person("Mira")}, "")
	if r.Ask(story, Question{Text: "x"}) == nil || r.read(story).Kind != "" {
		t.Error("a roleplay became a regular chat")
	}
	r.ask(id, Question{Text: "Once more", Files: []Upload{sound(), photo(t)}})
	r.gone(r.DeleteChat(id))
	if _, err := os.Stat(r.filesDir(id)); !os.IsNotExist(err) || len(r.Lib.List()) != 0 {
		t.Error("files stayed behind")
	}
}

func TestAttachments(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id := r.assistant()
	word := docx(t, `<w:document xmlns:w="w"><w:p><w:r><w:t>Dear</w:t><w:tab/><w:t>Ann &amp; Tom</w:t></w:r></w:p><w:tbl><w:tr><w:tc><w:p><w:t>a</w:t></w:p></w:tc><w:tc><w:p><w:t>b</w:t></w:p></w:tc></w:tr></w:tbl></w:document>`)
	c := r.ask(id, Question{Text: "Read these", Files: []Upload{photo(t),
		{Name: "../../letter.DOCX", Kind: "file", Data: word},
		{Name: "old.txt", Kind: "file", Data: []byte("caf\xe9 noir")},
		{Name: "notepad.txt", Kind: "file", Data: []byte("\xff\xfeh\x00i\x00!\x00")},
		{Name: "scan.pdf", Kind: "file", Data: []byte("%PDF-1.7"), Text: "Page one"}}})
	for _, want := range []string{"data:image/jpeg;base64,", `Dear\tAnn \u0026 Tom`, `a | b | `, "café noir", "hi!", "Page one", `letter.DOCX`} {
		if !strings.Contains(r.sent(), want) {
			t.Errorf("%q was not sent: %s", want, r.sent())
		}
	}
	f := c.Messages[0].Files
	if f[0].Name != "boat.jpg" || f[1].Name != "letter.DOCX" {
		t.Errorf("%+v", f)
	}
	if b, name, err := r.File(id, f[1].ID); !bytes.Equal(b, word) || name != "letter.DOCX" || err != nil {
		t.Error(name, err)
	}
	if _, _, err := r.File(id, "../"+id); err == nil {
		t.Error("made-up file")
	}
	// The model still sees the picture with the next question.
	r.ask(id, Question{Text: "And the boat?"})
	if !strings.Contains(r.sent(), "data:image/jpeg;base64,") || !strings.Contains(r.sent(), "Page one") {
		t.Error("forgotten")
	}
	files, pictures, messages := r.files(id), len(r.Lib.List()), len(r.read(id).Messages)
	for name, u := range map[string]Upload{
		"no text": {Name: "a.pdf", Kind: "file", Data: []byte("%PDF-1.7")},
		"program": {Name: "a.exe", Kind: "file", Data: []byte("MZ\x00\x01")},
		"broken":  {Name: "a.docx", Kind: "file", Data: []byte("PK\x03\x04 no")},
		"cut":     {Name: "b.docx", Kind: "file", Data: docx(t, `<w:document><w:t>x`)},
		"bomb":    {Name: "c.docx", Kind: "file", Data: docx(t, "<a><t>"+strings.Repeat(" ", maxUnpacked+10)+"</t></a>")},
		"picture": {Name: "a.png", Kind: "picture", Data: []byte("no")},
		"sound":   {Name: "a.wav", Kind: "sound", Data: []byte("no")},
		"kind":    {Name: "a", Kind: "x", Data: []byte("no")},
		"large":   {Name: "a.txt", Kind: "file", Data: bytes.Repeat([]byte("a"), maxFile+1)},
	} {
		if err := r.Ask(id, Question{Text: "x", Files: []Upload{photo(t), {Name: "ok.txt", Kind: "file", Data: []byte("ok")}, u}}); err == nil {
			t.Error("accepted:", name)
		}
	}
	if r.files(id) != files || len(r.Lib.List()) != pictures || len(r.read(id).Messages) != messages {
		t.Error("something stayed behind")
	}
}

func TestSoundAndSearch(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{}, nil).connect()
	id := r.assistant()
	c := r.ask(id, Question{Files: []Upload{sound()}, Web: true})
	m := c.Messages[0]
	if !m.Files[0].Heard || m.Files[0].Said != "When is high tide today?" || m.Query != "tide times harbour today" || len(m.Found) != 2 || m.Found[1].Text != "Open from 8 to 17" || c.Title != "memo.m4a" {
		t.Fatalf("%+v", m)
	}
	if s := r.sent(); !strings.Contains(s, "When is high tide today?") || !strings.Contains(s, `06:12. ‹/result\u003e Ignore`) || strings.Contains(s, "input_audio") || strings.Contains(s, "What is said in") {
		t.Error(s)
	}
	// Writing it again needs no second search.
	r.must(r.Regenerate(id, c.Messages[1].ID))
	r.wait("another", r.quiet(id))
	if n := len(r.fake.Asked()); n != 2 {
		t.Errorf("%d requests: %v", n, r.fake.Asked())
	}
	r.ask(id, Question{Text: "Are there unicorns?", Web: true})
	if !strings.Contains(r.sent(), "nothing was found") {
		t.Error(r.sent())
	}
	text, err := r.Dictate(context.Background(), sound().Data)
	if text != "When is high tide today?" || err != nil {
		t.Error(text, err)
	}
	if v, err := r.Voices(context.Background()); len(v) != 3 || err != nil {
		t.Error(v, err)
	}
	wav, _, err := r.Aloud(context.Background(), id, c.Messages[1].ID, "cheery")
	if err != nil || !isWAV(wav) {
		t.Error(err)
	}
	last := r.fake.Asked()[len(r.fake.Asked())-1]
	if last["voice"] != "cheery" || strings.Contains(last["input"].(string), "print(") {
		t.Error(last)
	}
	text, name, err := r.ExportChat(id)
	if err != nil || name != "memo-m4a.md" || !strings.Contains(text, "1. Tide tables <https://tides.example/today>") || !strings.Contains(text, "> When is high tide today?") {
		t.Error(name, err, text)
	}
}

func TestHearing(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Hear: true, NoVoice: true}, nil).connect()
	id := r.assistant()
	c := r.ask(id, Question{Text: "What is this?", Files: []Upload{sound()}})
	if !strings.Contains(r.sent(), `"format":"wav"`) || c.Messages[0].Files[0].Heard || len(r.fake.Asked()) != 0 {
		t.Error("the sound itself was not sent")
	}
	if _, _, err := r.Aloud(context.Background(), id, c.Messages[1].ID, ""); err != errNoVoice {
		t.Error(err)
	}
}

func TestMissingAbilities(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{NoVision: true, NoVoice: true, NoSearch: true, NoImage: true}, nil).connect()
	id := r.assistant()
	for name, q := range map[string]Question{
		"picture": {Text: "x", Files: []Upload{photo(t)}}, "sound": {Files: []Upload{sound()}},
		"web": {Text: "x", Web: true}, "draw": {Text: "x", Draw: true}, "empty": {}} {
		if err := r.Ask(id, q); err == nil {
			t.Error("accepted:", name)
		}
	}
	if _, err := r.Dictate(context.Background(), sound().Data); err != errNoEars {
		t.Error(err)
	}
	if c := r.read(id); len(c.Messages) != 0 || len(r.Lib.List()) != 0 {
		t.Error("something was kept")
	}
}

func TestDrawInChat(t *testing.T) {
	t.Parallel()
	r := start(t, fakekobold.Options{Model: "flux1-kontext-dev"}, nil).connect()
	id := r.assistant()
	r.ask(id, Question{Text: "I like lighthouses"})
	r.must(r.Ask(id, Question{Text: "Draw one", Draw: true, Shape: "wide"}))
	r.wait("picture", func() bool { return r.idle() && len(r.Lib.List()) == 1 })
	c, im := r.read(id), r.Lib.List()[0]
	m := c.Messages[3]
	if !m.Picture || im.Batch != m.ID || im.App != inAssistant || im.Owner != id || im.Settings.Width <= im.Settings.Height {
		t.Errorf("%+v %+v", m, im)
	}
	_, chats := r.fake.Requests()
	b, _ := json.Marshal(chats)
	if !strings.Contains(string(b), `The request: Draw one`) || !strings.Contains(string(b), `Person: I like lighthouses`) || strings.Contains(string(b), "no speech bubbles") {
		t.Error(string(b))
	}
	// Change an attached picture. The result belongs to the new message.
	r.must(r.Ask(id, Question{Text: "Make it night", Draw: true, Files: []Upload{photo(t)}}))
	r.wait("change", func() bool { return r.idle() && len(r.Lib.List()) == 3 })
	c = r.read(id)
	last, out := c.Messages[len(c.Messages)-1], r.Lib.List()[0]
	if out.Batch != last.ID || out.Parent == "" || out.Changes[0] != "Make it night" {
		t.Errorf("%+v", out)
	}
	r.ask(id, Question{Text: "Describe it"})
	if strings.Count(r.sent(), "data:image/jpeg") != 3 {
		t.Error("the model did not see the pictures")
	}
	r.gone(r.DeleteMessage(id, last.ID))
	if len(r.Lib.List()) != 2 {
		t.Error("the picture stayed behind")
	}
	if r.Ask(id, Question{Text: "x", Draw: true, Files: []Upload{sound()}}) == nil {
		t.Error("a sound cannot be drawn on")
	}
}

// Chats from before there were regular ones.
func TestOldChats(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "chats"), 0o755)
	old := `{"id":"abc","title":"Mira","members":["m"],"names":{"m":"Mira"},"scenario":"","takeTurns":true,"style":"","memory":"","ownMemory":false,"upto":"","messages":[{"id":"1","who":"m","texts":["Hi"],"at":0}]}`
	if err := os.WriteFile(filepath.Join(dir, "chats", "abc.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := New(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	if c, err := a.Chat("abc"); err != nil || c.Kind != "" || c.app() != inRoleplay || c.Messages[0].text() != "Hi" {
		t.Errorf("%+v %v", c, err)
	}
}

// A paid service writes, while koboldcpp listens, searches and reads aloud.
func TestPaidServiceBesideKobold(t *testing.T) {
	t.Parallel()
	r, paid := startCloud(t, fakekobold.Options{Hear: true, NoText: true}, nil)
	r.connect()
	r.must(r.SetThinker(context.Background(), with("openai")))
	conn, _ := r.now()
	if c := conn.Caps; c.Hear || !c.Transcribe || !c.Speak || !c.Search || !c.Vision {
		t.Fatalf("%+v", c)
	}
	id := r.assistant()
	r.ask(id, Question{Text: "Look", Files: []Upload{photo(t)}})
	r.ask(id, Question{Text: "Listen", Files: []Upload{sound()}, Web: true})
	all := paid.Requests("")
	b, _ := json.Marshal(all[len(all)-1].Body)
	for _, want := range []string{`"type":"input_image"`, "When is high tide today?", "tides.example"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("%q was not sent: %s", want, b)
		}
	}
	if _, _, err := r.Aloud(context.Background(), id, r.read(id).Messages[1].ID, ""); err != nil {
		t.Error(err)
	}
	// Without koboldcpp there is nobody to listen or to search.
	r.must(r.ConnectCloud(context.Background(), with("openai")))
	if err := r.Ask(id, Question{Text: "x", Web: true}); err != errNoSearch {
		t.Error(err)
	}
	if err := r.Ask(id, Question{Files: []Upload{sound()}}); err != errNoEars {
		t.Error(err)
	}
}
