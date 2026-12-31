package cloud

import (
	"strings"
	"testing"
)

func TestParseOwn(t *testing.T) {
	for in, want := range map[string]string{
		"localhost:11434": "http://localhost:11434", " http://127.0.0.1:1234/v1/ ": "http://127.0.0.1:1234", "192.168.0.4:8080/v1": "http://192.168.0.4:8080",
		"https://llm.example.com/api/v1/chat/completions": "https://llm.example.com/api", "llm.example.com": "https://llm.example.com", "8.8.8.8": "https://8.8.8.8",
		"": "", "ftp://x": "", "http://me:pw@x": "", "not an address": "",
	} {
		if got, err := ParseOwn(in); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for base, want := range map[string]bool{"http://localhost:1": true, "http://10.0.0.2": true, "http://100.100.1.1": true, "http://box.lan": true, "http://8.8.8.8": false, "http://a.com": false, "https://a.com": true} {
		if KeySafe(base) != want {
			t.Error(base)
		}
	}
}

func TestThoughtsAreLeftOut(t *testing.T) {
	for in, want := range map[string]string{
		"Hello": "Hello", "<think>a</think>\n\nHello": "Hello", " \n<think>a<b></think>Hi <think>": "Hi <think>", "<th": "<th", "<thing> Hi": "<thing> Hi",
		"<think>never ends": "", "": "",
	} {
		for size := 1; size < 8; size++ {
			var said strings.Builder
			a := aloud{piece: func(s string) { said.WriteString(s) }}
			for i := 0; i < len(in); i += size {
				a.add(in[i:min(len(in), i+size)])
			}
			a.end()
			if said.String() != want || a.all.String() != want {
				t.Errorf("%q in pieces of %d: %q", in, size, said.String())
			}
		}
	}
}

func TestCostIn(t *testing.T) {
	for in, want := range map[string]float64{
		`{"usage":{"cost":0.5}}`: 0.5, "data: {\"choices\":[]}\n\ndata: {\"usage\":{\"cost\":0.002}}\n\ndata: [DONE]\n": 0.002,
		`{"usage":{}}`: -1, "": -1, `{"usage":{"cost":-3}}`: -1, `{"usage":{"cost":0}}`: 0,
	} {
		if got, ok := costIn([]byte(in)); ok != (want >= 0) || (ok && got != want) {
			t.Error(in, got, ok)
		}
	}
}
