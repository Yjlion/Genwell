package models

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Detection is Genwell's best guess at a model's family.
type Detection struct {
	Family string `json:"family"`
	Fast   bool   `json:"fast"`
	Steps  int    `json:"steps"`  // steps named in the filename, e.g. "8step"
	Source string `json:"source"` // "saved", "file", "name" or "unknown"
}

var (
	sepRe   = regexp.MustCompile(`[^a-z0-9]+`)
	stepsRe = regexp.MustCompile(`\b(\d{1,2}) ?steps?\b`)
	sdxsRe  = regexp.MustCompile(`\bsdxs\b`)
	fastRe  = regexp.MustCompile(`\b(turbo|lightning|hyper|hypersd|lcm|dmd2?|rapid|flash|schnell|lightx2v|sdxs|\d{1,2} ?steps?)\b`)
	xlRe    = regexp.MustCompile(`(sdxl|\bxl\b|xl\b|\bxl)`)
	sd1Re   = regexp.MustCompile(`\b(sd ?v?1 ?[45]|v1 ?5|sd ?1|1 5|15pruned|deliberate|realistic ?vision\w*|dreamshaper|anything\w*|counterfeit\w*|meina\w*|epicrealism|absolutereality)\b`)
	flux3Re = regexp.MustCompile(`\bflux ?3\b`)
	mossRe  = regexp.MustCompile(`(\bmoss\b|\bmossimage|\bkromoss)`)
	animeRe = regexp.MustCompile(`(illustrious|\billu|noob|\bwai|animagine|hassaku|\bil\b)`)
)

func normal(name string) string {
	return strings.TrimSpace(sepRe.ReplaceAllString(strings.ToLower(name), " "))
}

// DetectName guesses from the filename alone.
func DetectName(name string) Detection {
	n := normal(name)
	d := Detection{Source: "name", Fast: fastRe.MatchString(n)}
	if m := stepsRe.FindStringSubmatch(n); m != nil {
		d.Steps, _ = strconv.Atoi(m[1])
	} else if sdxsRe.MatchString(n) { // always distilled to a single step
		d.Steps = 1
	}
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(n, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("kontext"):
		d.Family = "kontext"
	case mossRe.MatchString(n):
		d.Family = "moss"
	case flux3Re.MatchString(n): // before Flux 2, which has a klein too
		d.Family = "flux3-klein"
		if has("base") {
			d.Family = "flux3-klein-base"
		}
	case has("flux 2", "flux2", "klein"):
		d.Family = "flux2-dev"
		if has("klein") {
			d.Family = "flux2-klein"
			if has("base") {
				d.Family = "flux2-klein-base"
			}
		}
	case has("chroma"):
		d.Family = "chroma"
	case has("z image", "zimage") || regexp.MustCompile(`\bzit\b`).MatchString(n):
		d.Family = "zimage"
		if has("turbo") || !has("z image", "zimage") {
			d.Family = "zimage-turbo"
		}
	case has("qwen"):
		d.Family = "qwen"
		if has("edit") {
			d.Family = "qwen-edit"
		}
	case has("flux"):
		d.Family = "flux-dev"
		if has("schnell") {
			d.Family = "flux-schnell"
		}
	case has("pony"):
		d.Family = "pony"
	case animeRe.MatchString(n):
		d.Family = "illustrious"
	case has("sd3", "sd 3", "stable diffusion 3"):
		d.Family = "sd3"
	case xlRe.MatchString(n):
		d.Family = "sdxl"
	case has("sd2", "sd 2", "v2 1", "stable diffusion 2"):
		d.Family = "sd2"
	case sdxsRe.MatchString(n):
		d.Family = "sdxs"
	case sd1Re.MatchString(n):
		d.Family = "sd15"
	default:
		d.Family, d.Source = "other", "unknown"
	}
	return d
}

// Families that share an architecture, so only the name tells them apart.
// The first entry is the fallback.
var groups = map[string][]string{
	"sd15":   {"sd15", "sdxs"},
	"sdxl":   {"sdxl", "pony", "illustrious"},
	"flux":   {"flux-dev", "kontext"},
	"flux2":  {"flux2-dev"},
	"klein":  {"flux2-klein", "flux2-klein-base"},
	"zimage": {"zimage-turbo", "zimage"},
	"qwen":   {"qwen", "qwen-edit"},
}

// Detect prefers the model file itself, when it can be read, and uses the
// name for what the file cannot tell.
func Detect(name, path string) Detection {
	d := DetectName(name)
	if path == "" {
		return d
	}
	arch, err := fileArch(path)
	if err != nil || arch == "" {
		return d
	}
	d.Source = "file"
	members, ok := groups[arch]
	if !ok {
		d.Family = arch
		return d
	}
	for _, m := range members {
		if m == d.Family {
			return d
		}
	}
	d.Family = members[0]
	return d
}

// fileArch reads only the header (tensor names), never the weights.
func fileArch(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var magic [8]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if string(magic[:4]) == "GGUF" {
		names, arch, err := ggufNames(bufio.NewReaderSize(f, 1<<20))
		if err != nil {
			return "", err
		}
		if a := archOf(names); a != "" {
			return a, nil
		}
		return map[string]string{"sd1": "sd15", "sdxl": "sdxl", "sd3": "sd3", "qwen_image": "qwen"}[arch], nil
	}
	names, err := safetensorsNames(f, binary.LittleEndian.Uint64(magic[:]))
	if err != nil {
		return "", err
	}
	return archOf(names), nil
}

func safetensorsNames(r io.Reader, size uint64) ([]string, error) {
	if size < 2 || size > 100<<20 {
		return nil, errors.New("not a safetensors file")
	}
	buf := make([]byte, 8+size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(buf[8:], &m); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	return names, nil
}

func archOf(names []string) string {
	has := func(sub string) bool {
		for _, n := range names {
			if strings.Contains(n, sub) {
				return true
			}
		}
		return false
	}
	switch {
	case has("double_stream_modulation_img"):
		if has("single_blocks.47.") || has("single_transformer_blocks.47.") {
			return "flux2"
		}
		return "klein"
	case has("emb_in.image.weight") && has("txt_mode_blocks."):
		if has("ref_time_in.") { // only the distilled version has it
			return "flux3-klein"
		}
		return "flux3-klein-base"
	case has("video_embedder.weight") && has("shared_block_modulation.weight"):
		return "moss"
	case has("distilled_guidance_layer"):
		return "chroma"
	case has("joint_blocks."):
		return "sd3"
	case has("cap_embedder.0.") && has("cap_pad_token"):
		return "zimage"
	case has("transformer_blocks.0.img_mod.1.weight"):
		return "qwen"
	case has("double_blocks.0.img_mod") || has("single_transformer_blocks.0.norm.linear"):
		if has("guidance_in.") || has("guidance_embedder.") {
			return "flux"
		}
		return "flux-schnell"
	case has("input_blocks.") || has("down_blocks."):
		if has("conditioner.embedders.1") || has("add_embedding.") || has("label_emb.0.0.") {
			return "sdxl"
		}
		if has("cond_stage_model.model.") {
			return "sd2"
		}
		return "sd15"
	}
	return ""
}

// ggufNames reads tensor names and general.architecture from a GGUF header.
func ggufNames(r *bufio.Reader) (names []string, arch string, err error) {
	var head struct {
		Magic, Version uint32
		Tensors, KVs   uint64
	}
	le := binary.LittleEndian
	if err = binary.Read(r, le, &head); err != nil {
		return
	}
	if head.Version < 2 || head.Tensors > 1<<20 || head.KVs > 1<<20 {
		return nil, "", errors.New("unsupported gguf")
	}
	u32 := func() (v uint32) { e := binary.Read(r, le, &v); err = errors.Join(err, e); return }
	u64 := func() (v uint64) { e := binary.Read(r, le, &v); err = errors.Join(err, e); return }
	skip := func(n uint64) {
		if n > 1<<31 {
			err = errors.New("bad gguf")
			return
		}
		_, e := io.CopyN(io.Discard, r, int64(n))
		err = errors.Join(err, e)
	}
	str := func() string {
		n := u64()
		if err != nil || n > 1<<24 {
			err = errors.Join(err, errors.New("bad gguf string"))
			return ""
		}
		b := make([]byte, n)
		_, e := io.ReadFull(r, b)
		err = errors.Join(err, e)
		return string(b)
	}
	size := map[uint32]uint64{0: 1, 1: 1, 2: 2, 3: 2, 4: 4, 5: 4, 6: 4, 7: 1, 10: 8, 11: 8, 12: 8}
	for i := uint64(0); i < head.KVs && err == nil; i++ {
		key, typ := str(), u32()
		switch typ {
		case 8:
			if v := str(); key == "general.architecture" {
				arch = v
			}
		case 9:
			et, n := u32(), u64()
			if et == 8 {
				for j := uint64(0); j < n && err == nil; j++ {
					_ = str()
				}
			} else if s, ok := size[et]; ok && n < 1<<30 {
				skip(n * s)
			} else {
				return nil, "", errors.New("bad gguf array")
			}
		default:
			s, ok := size[typ]
			if !ok {
				return nil, "", errors.New("bad gguf value")
			}
			skip(s)
		}
	}
	for i := uint64(0); i < head.Tensors && err == nil; i++ {
		names = append(names, str())
		dims := u32()
		skip(uint64(dims)*8 + 4 + 8)
	}
	return names, arch, err
}
