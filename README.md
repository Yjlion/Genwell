# Genwell

A simple desktop app for generating images with local AI models. It runs entirely on your own machine, with no cloud or account needed.

Genwell connects to [koboldcpp](https://github.com/LostRuins/koboldcpp) and makes its image, text and vision models work together:

- **Improve my prompt** rewrites your idea the way the loaded image model likes it. You can edit the result or keep your own words.
- **Variations and sequences** turn one idea into a set of prompts, which you can edit before anything is generated.
- **Checking** has the vision model look at each picture for mistakes and suggest a fix. You press **Fix**, or switch on **Auto-fix**.
- **Settings are chosen for you**, per model: size, steps, CFG, sampler and prompt style.

## Get it

Download one file from [Releases](https://github.com/yjlion/genwell/releases):

- **Windows:** `genwell.exe`. Windows may warn that it is unknown, because it is not signed: choose *More info*, then *Run anyway*.
- **Linux:** `genwell-linux-x64`. Make it executable first: `chmod +x genwell-linux-x64`.

There is nothing to install. It runs from any folder or a USB disk, and keeps pictures and settings in `genwell-data` beside it. The window uses Edge, Chrome, Chromium or Brave, whichever you have. Without one, Genwell opens in a tab of your default browser.

## Set up koboldcpp

1. Choose an image model under **Image Gen**.
2. To improve prompts and plan sets, choose a text model too.
3. To check pictures, use a text model that supports vision, with its matching **mmproj** file.
4. Launch koboldcpp, then Genwell. It connects to `http://127.0.0.1:5001` by itself.

For a different address, click the model name at the top left. Other PCs on your network and `https://` tunnels work, with or without a password.

`https://lite.koboldai.net/` also works, but it has no server of its own: it runs on AI Horde, a network of volunteers' PCs. Prompts and pictures sent there are **not private**, so Genwell asks first.

## How mistakes are fixed

| Situation | What Fix does |
|---|---|
| The model can edit pictures (Kontext, Qwen Image Edit, Flux 2) | Tells it what to change |
| A small flaw in one place | Redraws only that area, enlarged, and blends it in |
| Something missing or wrong overall | Rewrites the prompt and tries again with the same seed |

You can also paint an area yourself, or describe a change. Earlier versions are always kept.

Vision models miss things, small ones especially. "No issues found" means that no mistake was spotted, not that there is none.

## Supported models

SD 1.5, SD 2, SD 3, SDXL, Pony, Illustrious and NoobAI, Flux 1, Flux Kontext, Flux 2, Chroma, Z-Image, Qwen Image and Qwen Image Edit, with their Turbo and Lightning versions. Genwell recognises them from the model file when koboldcpp runs on the same PC, and otherwise from the file name. For anything else it asks. **… settings** in the top bar shows what was chosen and lets you change it.

### Try your model

The starting values are recommendations, not measurements from your PC. For a new model:

1. Generate four pictures of a person waving, without improving the prompt. They should look clean, not washed out or burnt. If not, check **Kind of model** in the settings.
2. Improve the prompt and generate again. The style should suit the model: tags for Pony and Illustrious, sentences for Flux.
3. Open a picture with a bad hand, press **Check**, then **Fix**. If the flaw is missed, paint over it instead.

If a model needs different values, please open an issue with its name and what worked.

## Options

```
genwell --data <folder>   keep pictures and settings somewhere else
genwell --no-window       print the address instead of opening a window
```

## Build it yourself

You need Go and Node.js.

```bash
cd web && npm ci && npm run build && cd ..
go build -o genwell .
```

`go run ./cmd/fakekobold` starts a stand-in koboldcpp, to try the interface without a graphics card. Tests: `go test ./...`, and the end-to-end tests as in [build.yml](.github/workflows/build.yml).
