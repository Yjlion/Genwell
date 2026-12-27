package models

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yjlion/genwell/internal/backend"
)

func TestDetectName(t *testing.T) {
	for name, want := range map[string]struct {
		family string
		fast   bool
		steps  int
	}{
		"juggernautXL_v9Rundiffusionphoto2":     {"sdxl", false, 0},
		"sd_xl_base_1.0":                        {"sdxl", false, 0},
		"sdxl_lightning_4step":                  {"sdxl", true, 4},
		"DreamShaperXL_Turbo_v2_1":              {"sdxl", true, 0},
		"ponyDiffusionV6XL_v6StartWithThisOne":  {"pony", false, 0},
		"waiIllustriousSDXL_v150":               {"illustrious", false, 0},
		"noobaiXLNAIXL_vPred10Version":          {"illustrious", false, 0},
		"v1-5-pruned-emaonly":                   {"sd15", false, 0},
		"realisticVisionV60B1_v51VAE":           {"sd15", false, 0},
		"dreamshaper_8":                         {"sd15", false, 0},
		"flux1-dev-Q4_K_S":                      {"flux-dev", false, 0},
		"flux1-schnell-Q8_0":                    {"flux-schnell", true, 0},
		"flux1-kontext-dev-Q5_K_M":              {"kontext", false, 0},
		"flux2-dev-Q4_K_M":                      {"flux2-dev", false, 0},
		"FLUX.2-klein-4B-Q8_0":                  {"flux2-klein", false, 0},
		"flux-2-klein-base-9b":                  {"flux2-klein-base", false, 0},
		"Chroma1-HD-Q8_0":                       {"chroma", false, 0},
		"z_image_turbo-Q8_0":                    {"zimage-turbo", true, 0},
		"z-image-Q6_K":                          {"zimage", false, 0},
		"Qwen_Image-Q4_K_M":                     {"qwen", false, 0},
		"Qwen-Image-Edit-2511-Lightning-8steps": {"qwen-edit", true, 8},
		"sd3.5_medium":                          {"sd3", false, 0},
		"mysteryModel_v2":                       {"other", false, 0},
		"flux3-image-klein-Q4_K":                {"flux3-klein", false, 0},
		"FLUX.3-image-klein-Q8_0":               {"flux3-klein", false, 0},
		"flux-3-image-klein-base-Q4_K_M":        {"flux3-klein-base", false, 0},
		"MOSS-Image-SFT-Q5_K":                   {"moss", false, 0},
		"moss_image_base_bf16":                  {"moss", false, 0},
		"MOSS-Image-SFT-8-steps-dmd":            {"moss", true, 8},
		"moss-image-anime-turbo":                {"moss", true, 0},
		"sdxs-512-tinySDdistilled_Q8_0":         {"sdxs", true, 1},
	} {
		d := DetectName(name)
		if d.Family != want.family || d.Fast != want.fast || d.Steps != want.steps {
			t.Errorf("%s: got %+v want %+v", name, d, want)
		}
	}
	if DetectName("mysteryModel_v2").Source != "unknown" {
		t.Error("unknown models must ask")
	}
}

func safetensors(t *testing.T, names ...string) string {
	m := map[string]any{"__metadata__": map[string]string{"format": "pt"}}
	for _, n := range names {
		m[n] = map[string]any{"dtype": "F16", "shape": []int{1}, "data_offsets": []int{0, 2}}
	}
	js, _ := json.Marshal(m)
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, uint64(len(js)))
	b.Write(js)
	p := filepath.Join(t.TempDir(), "m.safetensors")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func gguf(t *testing.T, arch string, names ...string) string {
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	s := func(v string) { w(uint64(len(v))); b.WriteString(v) }
	b.WriteString("GGUF")
	w(uint32(3))
	w(uint64(len(names)))
	w(uint64(3))
	s("general.quantization_version")
	w(uint32(4))
	w(uint32(2))
	s("tags")
	w(uint32(9))
	w(uint32(8))
	w(uint64(2))
	s("a")
	s("b")
	s("general.architecture")
	w(uint32(8))
	s(arch)
	for _, n := range names {
		s(n)
		w(uint32(2))
		w([]uint64{4, 4})
		w(uint32(0))
		w(uint64(0))
	}
	p := filepath.Join(t.TempDir(), "m.gguf")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDetectFile(t *testing.T) {
	unet := "model.diffusion_model.input_blocks.0.0.weight"
	for _, c := range []struct{ name, path, want string }{
		{"mystery", safetensors(t, unet), "sd15"},
		{"mystery", safetensors(t, unet, "conditioner.embedders.1.model.ln_final.weight"), "sdxl"},
		{"sdxs-512-tinySDdistilled_Q8_0", safetensors(t, unet), "sdxs"},
		{"myPonyMix", safetensors(t, unet, "conditioner.embedders.1.model.ln_final.weight"), "pony"},
		{"dreamshaper_8", safetensors(t, unet, "model.diffusion_model.label_emb.0.0.weight"), "sdxl"}, // the file beats the name
		{"mystery", gguf(t, "flux", "double_blocks.0.img_mod.lin.weight", "guidance_in.in_layer.weight"), "flux-dev"},
		{"mystery", gguf(t, "flux", "double_blocks.0.img_mod.lin.weight"), "flux-schnell"},
		{"kontext-Q4", gguf(t, "flux", "double_blocks.0.img_mod.lin.weight", "guidance_in.in_layer.weight"), "kontext"},
		{"mystery", gguf(t, "", "double_blocks.0.img_attn.x", "distilled_guidance_layer.in_proj.weight"), "chroma"},
		{"mystery", gguf(t, "", "double_stream_modulation_img.lin.weight", "single_blocks.47.linear1.weight"), "flux2-dev"},
		{"mystery", gguf(t, "", "double_stream_modulation_img.lin.weight"), "flux2-klein"},
		{"mystery", gguf(t, "lumina2", "cap_embedder.0.weight", "cap_pad_token"), "zimage-turbo"},
		{"mystery", gguf(t, "qwen_image", "transformer_blocks.0.img_mod.1.weight"), "qwen"},
		{"mystery", gguf(t, "sd1", "nothing.useful"), "sd15"},
		{"mystery", gguf(t, "flux", "emb_in.image.weight", "txt_mode_blocks.0.q_proj.weight", "ref_time_in.in_layer.weight"), "flux3-klein"},
		{"mystery", gguf(t, "flux", "emb_in.image.weight", "txt_mode_blocks.0.q_proj.weight", "time_in.in_layer.weight"), "flux3-klein-base"},
		{"flux3-klein-base", safetensors(t, "emb_in.image.weight", "txt_mode_blocks.0.q_proj.weight", "ref_time_in.in_layer.weight"), "flux3-klein"}, // the file beats the name
		{"mystery", gguf(t, "moss_image", "video_embedder.weight", "shared_block_modulation.weight"), "moss"},
	} {
		d := Detect(c.name, c.path)
		if d.Family != c.want || d.Source != "file" {
			t.Errorf("%s %s: got %+v want %s", c.name, filepath.Base(c.path), d, c.want)
		}
	}
	bad := filepath.Join(t.TempDir(), "x.gguf")
	_ = os.WriteFile(bad, []byte("GGUF\x03\x00\x00\x00\xff\xff\xff\xff\xff\xff\xff\xff\xff"), 0o600)
	if d := Detect("sdxl", bad); d.Source != "name" || d.Family != "sdxl" {
		t.Errorf("damaged file should fall back to the name, got %+v", d)
	}
}

func TestProfilesAreSane(t *testing.T) {
	caps := backend.Caps{Samplers: []backend.Sampler{{Name: "Euler", Aliases: []string{"euler", "k_euler"}}, {Name: "Euler A", Aliases: []string{"euler_a"}}}, Schedulers: []string{"karras"}}
	for _, base := range All() {
		for _, fast := range []bool{false, true} {
			p := Get(base.ID, fast, 0)
			for _, shape := range []string{"square", "portrait", "landscape", "wide"} {
				s := Resolve(p, Override{}, caps, shape)
				if s.Width%64 != 0 || s.Height%64 != 0 || s.Steps < 1 || s.Steps > 80 || s.CFG < 1 || s.Sampler == "" {
					t.Errorf("%s %s: %+v", p.ID, shape, s)
				}
				if a, want := float64(s.Width*s.Height), float64(p.Side*p.Side); a < want*0.8 && p.MaxSide == 0 || a > want*1.8 {
					t.Errorf("%s %s: odd pixel count %dx%d", p.ID, shape, s.Width, s.Height)
				}
			}
			if UsesNegative(p.CFG) && p.Negative == "" {
				t.Errorf("%s: uses negatives but has no default", p.ID)
			}
			if fast && !base.Fast && p.Steps > 9 {
				t.Errorf("%s: fast version with %d steps", p.ID, p.Steps)
			}
		}
	}
	if s := Resolve(Get("sdxl", true, 4), Override{}, caps, ""); s.Steps != 4 {
		t.Errorf("filename step count ignored: %+v", s)
	}
	// Karras and exponential give no picture at all with a single step.
	one := 1
	if s := Resolve(Get("sd15", false, 0), Override{Steps: &one}, caps, ""); s.Scheduler != "" {
		t.Errorf("one step with a scheduler that needs more: %+v", s)
	}
	// Samplers the server does not list are never sent.
	if s := Resolve(Get("sdxl", false, 0), Override{}, backend.Caps{}, ""); s.Sampler != "" || s.Scheduler != "" {
		t.Errorf("sent unlisted sampler: %+v", s)
	}
}

func TestSDXS(t *testing.T) {
	caps := backend.Caps{Samplers: []backend.Sampler{{Name: "Euler"}}, Schedulers: []string{"karras", "sgm_uniform"}}
	p := Get("sdxs", true, 1)
	for shape, want := range map[string][2]int{"square": {512, 512}, "portrait": {384, 576}, "landscape": {576, 384}, "wide": {576, 320}} {
		if s := Resolve(p, Override{}, caps, shape); s.Width != want[0] || s.Height != want[1] || s.Steps != 1 || s.CFG != 1 || s.Scheduler != "sgm_uniform" {
			t.Errorf("%s: %+v", shape, s)
		}
	}
	// koboldcpp draws one step whatever is asked, and nothing at all with karras.
	steps, cfg, sched := 20, 7.0, "karras"
	if s := Resolve(p, Override{Steps: &steps, CFG: &cfg, Scheduler: &sched}, caps, "square"); s.Steps != 1 || s.CFG != 1 || s.Scheduler != "" {
		t.Errorf("overrides: %+v", s)
	}
	for _, ratio := range []float64{0.3, 0.66, 1, 1.5, 3} {
		if w, h := p.FitArea(ratio, 512); max(w, h) > 576 {
			t.Errorf("ratio %v: %dx%d", ratio, w, h)
		}
	}
}

func TestSD15Sizes(t *testing.T) {
	p := Get("sd15", false, 0)
	for shape, want := range map[string][2]int{"square": {512, 512}, "portrait": {512, 768}, "landscape": {768, 512}, "wide": {768, 448}} {
		if w, h := p.Size(512, shape); w != want[0] || h != want[1] {
			t.Errorf("%s: %dx%d", shape, w, h)
		}
	}
}

func TestSideIsLimited(t *testing.T) {
	for want, side := range map[int]int{256: 0, 2048: 100000, 768: 768} {
		if got := Side(Get("sdxl", false, 0), Override{Side: &side}); got != want {
			t.Errorf("%d became %d", side, got)
		}
	}
}
