# Models and settings

## Supported models

SD 1.5, SDXS, SD 2, SD 3, SDXL, Pony, Illustrious and NoobAI, Flux 1, Flux Kontext, Flux 2, Flux 3 klein, Chroma, Z-Image, Qwen Image, Qwen Image Edit and MOSS-Image, with their Turbo and Lightning versions.

Genwell recognises them from the model file when koboldcpp runs on the same PC, and otherwise from the file name. For anything else it asks.

Genwell can also use [paid services](getting-started.md#paid-services) instead of a model on your PC. They choose their own settings, so only the size can be changed.

## Change the settings

**… settings** in the top bar shows what was chosen and lets you change it. Changes are remembered for that model only, and **Back to automatic** undoes them.

![The settings chosen for an SDXL model](screenshots/settings.png)

## SD 1.5

These models learned from 512×512 pictures, and can draw their subject twice in much wider ones. Genwell uses 512×512, 512×768, 768×512 and, for Wide, 768×448.

## SDXS

SDXS is a very small and fast model that draws in a single step. On koboldcpp 1.127, `sdxs-512-tinySDdistilled` makes clean pictures at 512×512 and below, but draws heads and bodies twice at larger sizes. Genwell therefore uses 512×512, 384×576, 576×384 and 576×320.

- Steps and CFG are not offered, because koboldcpp gave the same picture whatever they were.
- The prompt matters most, and another seed changes little. **Improve my prompt** writes short prompts for this model, with a large subject. It asks for a photo unless you name an art style.
- To choose between several pictures, use **Variations**, which changes the prompt itself.
- Hands are often wrong, and two or more subjects can be miscounted or mixed up. One clear subject works best.
- To get larger pictures, load an upscaler in koboldcpp. **Upscale 1.5×** is switched off, because the model would redraw the picture with mistakes.

## Flux 3 klein and MOSS-Image

Both need koboldcpp 1.124 or later.

- **Flux 3 klein** uses 16 steps, and **Flux 3 klein base** 28 steps with CFG 3.5. Both can edit pictures.
- **MOSS-Image** uses 30 steps with CFG 3. For the best quality, set **Steps** to 50. It needs a separate LoRA to edit pictures, so Genwell does not treat it as a model that can.

These values come from the models' documentation. Flux 3 klein and MOSS-Image SFT gave clean pictures with them in a small test. Flux 3 klein base, MOSS-Image Base and 50 steps have not been tried yet.

## How long a picture takes

Rough times for one 1024×1024 picture on a laptop with an RTX 4060 (8 GB), using Q4 model files:

| Model | Steps | New picture | Edit |
|---|---|---|---|
| Flux 2 klein 4B | 4 | 14 seconds | 25 seconds |
| Z-Image Turbo | 9 | 32 seconds | – |
| Flux 3 klein | 16 | 39 seconds | 1½ minutes |
| MOSS-Image SFT | 30 | 2¾ minutes | – |

Your times depend on your graphics card and the model file.

## Try your model

The starting values are recommendations, not measurements from your PC. For a new model:

1. Generate four pictures of a person waving, without improving the prompt. They should look clean, not washed out or burnt. If not, check **Kind of model** in the settings.
2. Improve the prompt and generate again. The style should suit the model: tags for Pony and Illustrious, sentences for Flux.
3. Open a picture with a bad hand, press **Check**, then **Fix**. If the flaw is missed, [paint over it](using-genwell.md#paint-an-area) instead.

If a model needs different values, please [open an issue](https://github.com/yjlion/genwell/issues) with its name and what worked.
