# Genwell

A simple desktop app for making pictures, characters, chats and comics with local AI models. It can run entirely on your own machine, with no cloud or account needed. If you prefer, it can also use OpenAI, Google AI Studio (Gemini), Grok, Qwen, OpenRouter, NanoGPT or Plugsky with your own API key. OpenRouter also has free text models.

![A picture in Genwell with one issue found and a Fix button](docs/screenshots/problem.png)

*The picture shown is a test pattern, not the output of an image model.*

Genwell connects to [koboldcpp](https://github.com/LostRuins/koboldcpp) and makes its image, text and vision models work together. Ollama, LM Studio or an online service can do the writing instead. It is one program with five apps:

- **Images** turns an idea into pictures, looks for mistakes and fixes them.
- **Chat** answers questions, reads your pictures, documents and sound, and can draw, search the web and read aloud.
- **Characters** builds someone from a sentence, with a story, a voice and a portrait. It reads and writes SillyTavern character cards.
- **Roleplay** lets you talk with your characters, one at a time or in a group, draws the scene when you ask, and can read replies aloud.
- **Comics** goes from an idea to a script, drawn panels and speech bubbles, and exports PDF, CBZ, PNG or a webtoon strip.

A character you build once can be in your roleplay and your comics.

![A comic page in Genwell, with a speech bubble being placed](docs/screenshots/comics.png)

## Pictures that get checked and fixed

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
- [Images](docs/using-genwell.md): prompts, sets, checking and fixing
- [Chat](docs/chat.md): questions, files, sound and web search
- [Characters](docs/characters.md): build, draw, import and export them
- [Roleplay](docs/roleplay.md): groups, scenes and memory
- [Comics](docs/comics.md): script, pages, lettering and export
- [Models and settings](docs/models.md): what is supported, and trying a new model
- [Building](docs/building.md): build it yourself, run the tests

## Licence

[MIT](LICENSE). The lettering font in Comics, Comic Neue, has [its own](web/public/comic-neue-license.txt).
