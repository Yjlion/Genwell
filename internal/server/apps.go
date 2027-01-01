package server

import (
	"mime"
	"net/http"
	"strings"

	"github.com/yjlion/genwell/internal/ai"
	"github.com/yjlion/genwell/internal/app"
	"github.com/yjlion/genwell/internal/cards"
)

// postApps handles characters, chats and comics: /api/<app>/<action>, or
// /api/<app>/<id>/<action>.
func (s *Server) postApps(r *http.Request, p []string) (any, error) {
	a := s.App
	id, action := "", p[len(p)-1]
	switch len(p) {
	case 2:
	case 3:
		id = p[1]
	default:
		return nil, errUnknown
	}
	what := p[0] + "/" + action
	if id != "" {
		what = p[0] + "/*/" + action
	}
	switch what {
	case "characters/save":
		v, err := read[cards.Character](r)
		if err != nil {
			return nil, err
		}
		id, err := a.SaveCharacter(v)
		return map[string]string{"id": id}, err
	case "characters/patterns":
		v, err := read[struct {
			Keys  []string
			Regex bool
		}](r)
		return map[string][]string{"unusable": cards.Unusable(v.Keys, v.Regex)}, err
	case "characters/import":
		v, err := read[struct{ File []byte }](r)
		if err != nil {
			return nil, err
		}
		id, note, err := a.ImportCharacter(v.File)
		return map[string]string{"id": id, "note": note}, err
	case "characters/fill":
		v, err := read[struct {
			Idea string
			Have map[string]string
			Want []string
		}](r)
		if err != nil {
			return nil, err
		}
		return a.FillCharacter(r.Context(), v.Idea, v.Have, v.Want)
	case "characters/lore":
		v, err := read[struct {
			Idea  string
			Have  map[string]string
			Names []string
		}](r)
		if err != nil {
			return nil, err
		}
		list, err := a.WriteLore(r.Context(), v.Idea, v.Have, v.Names)
		return map[string]any{"entries": list}, err
	case "characters/look":
		v, err := read[struct{ Picture string }](r)
		if err != nil {
			return nil, err
		}
		look, err := a.LookAt(r.Context(), v.Picture)
		return map[string]string{"look": look}, err
	case "characters/*/delete":
		return binned(a.DeleteCharacter(id))
	case "characters/*/portrait":
		v, err := read[struct{ Picture []byte }](r)
		if err != nil {
			return nil, err
		}
		pic, err := a.Portrait(id, v.Picture)
		return map[string]string{"id": pic}, err

	case "chats/new":
		v, err := read[struct {
			Kind, Persona string
			Members       []string
		}](r)
		if err != nil {
			return nil, err
		}
		if v.Kind == app.Assistant {
			id, err := a.NewAssistantChat()
			return map[string]string{"id": id}, err
		}
		id, err := a.NewChat(v.Members, v.Persona)
		return map[string]string{"id": id}, err
	case "chats/*/change":
		v, err := read[app.ChatChange](r)
		if err != nil {
			return nil, err
		}
		return nil, a.ChangeChat(id, v)
	case "chats/*/say":
		v, err := read[struct{ Text string }](r)
		if err != nil {
			return nil, err
		}
		return nil, a.Say(id, v.Text)
	case "chats/*/ask":
		v, err := read[app.Question](r)
		if err != nil {
			return nil, err
		}
		return nil, a.Ask(id, v)
	case "chats/dictate":
		v, err := read[struct{ Sound []byte }](r)
		if err != nil {
			return nil, err
		}
		text, err := a.Dictate(r.Context(), v.Sound)
		return map[string]string{"text": text}, err
	case "chats/*/aloud":
		v, err := read[struct{ Message, Voice string }](r)
		if err != nil {
			return nil, err
		}
		sound, kind, err := a.Aloud(r.Context(), id, v.Message, v.Voice)
		return map[string]any{"sound": sound, "type": kind}, err
	case "chats/*/speak":
		v, err := read[struct{ Who string }](r)
		if err != nil {
			return nil, err
		}
		return nil, a.Speak(id, v.Who)
	case "chats/*/message":
		v, err := read[struct {
			Message                string
			Text                   *string
			At                     *int
			Delete, Rewrite, Again bool
		}](r)
		switch {
		case err != nil:
			return nil, err
		case v.Delete:
			return binned(a.DeleteMessage(id, v.Message))
		case v.Rewrite:
			return nil, a.Regenerate(id, v.Message)
		case v.Again && v.Text != nil:
			return nil, a.AskAgain(id, v.Message, *v.Text)
		}
		return nil, a.ChangeMessage(id, v.Message, v.Text, v.At)
	case "chats/*/branch":
		v, err := read[struct{ Message string }](r)
		if err != nil {
			return nil, err
		}
		id, err := a.Branch(id, v.Message)
		return map[string]string{"id": id}, err
	case "chats/*/stop":
		a.StopReply(id)
		return nil, nil
	case "chats/*/lore":
		n, err := a.UpdateLore(r.Context(), id)
		return map[string]int{"changed": n}, err
	case "chats/*/draw":
		return nil, a.DrawScene(id)
	case "chats/*/delete":
		return binned(a.DeleteChat(id))

	case "comics/save":
		v, err := read[app.Comic](r)
		if err != nil {
			return nil, err
		}
		return a.SaveComic(v)
	case "comics/outline":
		v, err := read[struct {
			Idea  string
			Pages int
			Cast  []ai.Person
		}](r)
		if err != nil {
			return nil, err
		}
		return a.Outline(r.Context(), v.Idea, v.Pages, v.Cast)
	case "comics/page":
		v, err := read[struct {
			Outline   ai.Outline
			N, Panels int
			Before    string
			RTL       bool
			Captions  bool
		}](r)
		if err != nil {
			return nil, err
		}
		panels, err := a.WritePage(r.Context(), v.Outline, v.N, v.Panels, v.Before, v.RTL, v.Captions)
		return map[string]any{"panels": panels}, err
	case "comics/*/delete":
		return binned(a.DeleteComic(id))
	case "comics/*/page":
		v, err := read[struct {
			N     int
			Page  []byte
			Strip bool
		}](r)
		if err != nil {
			return nil, err
		}
		return nil, a.ExportPage(id, v.N, v.Page, v.Strip)
	case "comics/*/export":
		v, err := read[struct {
			Format string
			Width  float64
		}](r)
		if err != nil {
			return nil, err
		}
		path, err := a.ExportComic(id, v.Format, v.Width)
		if err != nil {
			return nil, err
		}
		_ = s.Reveal(path) // it is there, even if no file manager is
		return map[string]string{"path": path}, nil
	}
	return nil, errUnknown
}

// binned tells the window what to restore for an undo.
func binned(id string, err error) (any, error) {
	return map[string]string{"trash": id}, err
}

// card sends a character card for saving.
func (s *Server) card(w http.ResponseWriter, id string, png bool) {
	b, name, err := s.App.ExportCharacter(id, png)
	if err != nil {
		answer(w, nil, err)
		return
	}
	ct := "application/json"
	if strings.HasSuffix(name, ".png") {
		ct = "image/png"
	}
	download(w, b, name, ct)
}

// download has the window save something. It is never shown, so a web page or
// a script among the person's files cannot run in Genwell.
func download(w http.ResponseWriter, b []byte, name, ct string) {
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	how := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	if how == "" {
		how = "attachment"
	}
	w.Header().Set("Content-Disposition", how)
	_, _ = w.Write(b)
}
