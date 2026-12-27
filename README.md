# Genwell

A simple desktop app for generating images with local AI models. It can run entirely on your own machine, with no cloud or account needed. If you prefer, it can also use OpenAI, Gemini, Grok or Qwen with your own API key.

![A picture in Genwell with one issue found and a Fix button](docs/screenshots/problem.png)

*The picture shown is a test pattern, not the output of an image model.*

Genwell connects to [koboldcpp](https://github.com/LostRuins/koboldcpp) and makes its image, text and vision models work together:

- **Improve my prompt** rewrites your idea the way the loaded image model likes it. You can edit the result or keep your own words.
- **Variations and sequences** turn one idea into a set of prompts, which you can edit before anything is generated.
- **Checking** has the vision model look at each picture for mistakes and suggest a fix. You press **Fix**, or switch on **Auto-fix**.
- **Your own pictures** can be changed, fixed and checked too.
- **Settings are chosen for you**, per model: size, steps, CFG, sampler and prompt style.

## Get it

Download one file from [Releases](https://github.com/yjlion/genwell/releases): `genwell.exe` for Windows or `genwell-linux-x64` for Linux. There is nothing to install, and it runs from any folder or a USB disk.

This is an early version. It works with real image models, but not every supported model has been tried, so some settings may need tuning.

## Documentation

- [Getting started](docs/getting-started.md): download, set up koboldcpp, connect
- [Using Genwell](docs/using-genwell.md): prompts, sets, checking and fixing
- [Models and settings](docs/models.md): what is supported, and trying a new model
- [Building](docs/building.md): build it yourself, run the tests
