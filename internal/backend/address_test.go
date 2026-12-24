package backend

import (
	"reflect"
	"testing"
)

func TestParseAddress(t *testing.T) {
	for in, want := range map[string]Target{
		"http://127.0.0.1:5001":                        {URLs: []string{"http://127.0.0.1:5001"}},
		" localhost:5001/ ":                            {URLs: []string{"http://localhost:5001", "https://localhost:5001"}},
		"http://0.0.0.0:5001/lite":                     {URLs: []string{"http://127.0.0.1:5001"}},
		"192.168.1.20":                                 {URLs: []string{"http://192.168.1.20:5001", "http://192.168.1.20"}},
		"http://pc.local:5001/sdui/":                   {URLs: []string{"http://pc.local:5001"}},
		"https://x.trycloudflare.com/":                 {URLs: []string{"https://x.trycloudflare.com"}},
		"https://x.trycloudflare.com/#a?b":             {URLs: []string{"https://x.trycloudflare.com"}},
		"https://home.example.com/kobold/v1/models":    {URLs: []string{"https://home.example.com/kobold"}},
		"x.trycloudflare.com":                          {URLs: []string{"https://x.trycloudflare.com", "http://x.trycloudflare.com", "http://x.trycloudflare.com:5001"}},
		"http://[::1]:5001":                            {URLs: []string{"http://[::1]:5001"}},
		"https://lite.koboldai.net/":                   {Horde: true},
		"lite.koboldai.net":                            {Horde: true},
		"https://aihorde.net/api":                      {Horde: true},
		"https://lite.koboldai.net/?local=1&port=5002": {URLs: []string{"http://127.0.0.1:5002", "https://127.0.0.1:5002"}},
		"https://lite.koboldai.net/?host=https://a.trycloudflare.com&key=pw": {URLs: []string{"https://a.trycloudflare.com"}, Password: "pw"},
	} {
		got, err := ParseAddress(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q\n got %+v %v\nwant %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "ftp://x", "http://", "::::"} {
		if got, err := ParseAddress(in); err == nil {
			t.Errorf("%q accepted as %+v", in, got)
		}
	}
}
