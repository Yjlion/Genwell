// Command fakekobold runs a stand-in koboldcpp, for trying Genwell's
// interface without a graphics card.
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/yjlion/genwell/internal/fakekobold"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:5001", "address")
	model := flag.String("model", "juggernautXL_v9", "image model name to report")
	step := flag.Duration("step", 60*time.Millisecond, "time per step")
	flag.Parse()
	s := fakekobold.New(fakekobold.Options{Model: *model, StepTime: *step})
	http.HandleFunc("/_test/options", func(w http.ResponseWriter, r *http.Request) {
		s.SetOptions(func(o *fakekobold.Options) { _ = json.NewDecoder(r.Body).Decode(o) })
	})
	cloud := fakekobold.NewCloud()
	own := &fakekobold.Own{Cloud: cloud, Kind: "ollama", Context: 8192}
	http.Handle("/own/", http.StripPrefix("/own", own))
	http.Handle("/cloud/", http.StripPrefix("/cloud", cloud))
	http.HandleFunc("/_test/cloud", func(w http.ResponseWriter, r *http.Request) {
		cloud.Look(func(c *fakekobold.Cloud) { _ = json.NewDecoder(r.Body).Decode(c) })
	})
	http.HandleFunc("/_test/requests", func(w http.ResponseWriter, r *http.Request) {
		images, chats := s.Requests()
		_ = json.NewEncoder(w).Encode(map[string]any{"images": images, "chats": chats, "cloud": cloud.Requests(""), "extras": s.Asked()})
	})
	http.Handle("/", s)
	log.Println("fake koboldcpp on http://" + *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
