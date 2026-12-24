# Models and settings

## Supported models

SD 1.5, SD 2, SD 3, SDXL, Pony, Illustrious and NoobAI, Flux 1, Flux Kontext, Flux 2, Chroma, Z-Image, Qwen Image and Qwen Image Edit, with their Turbo and Lightning versions.

Genwell recognises them from the model file when koboldcpp runs on the same PC, and otherwise from the file name. For anything else it asks.

## Change the settings

**… settings** in the top bar shows what was chosen and lets you change it. Changes are remembered for that model only, and **Back to automatic** undoes them.

![The settings chosen for an SDXL model](screenshots/settings.png)

## Try your model

The starting values are recommendations, not measurements from your PC. For a new model:

1. Generate four pictures of a person waving, without improving the prompt. They should look clean, not washed out or burnt. If not, check **Kind of model** in the settings.
2. Improve the prompt and generate again. The style should suit the model: tags for Pony and Illustrious, sentences for Flux.
3. Open a picture with a bad hand, press **Check**, then **Fix**. If the flaw is missed, [paint over it](using-genwell.md#paint-an-area) instead.

If a model needs different values, please [open an issue](https://github.com/yjlion/genwell/issues) with its name and what worked.
