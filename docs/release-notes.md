**Windows:** download `genwell.exe` and double-click it.
**Linux:** download `genwell-linux-x64`, make it executable (`chmod +x genwell-linux-x64`) and start it.

It is one file. Put it in any folder or on a USB disk; pictures and settings go in `genwell-data` beside it. Start [koboldcpp](https://github.com/LostRuins/koboldcpp) with an image model first. To improve prompts and check pictures, also load a text model with vision and its mmproj file.

Windows may warn that the program is unknown, because it is not signed. Choose *More info*, then *Run anyway*. If your antivirus reports a virus instead, do not run it: [follow these steps](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#if-your-antivirus-reports-a-virus).

**New**

- **Five apps in one:** Genwell now opens with Images, Chat, Characters, Roleplay and Comics. Images is the Genwell you know, with your pictures and settings.
- **[Chat](https://github.com/yjlion/genwell/blob/main/docs/chat.md):** ask anything, and attach pictures, text, PDF and Word files or sound. It can draw, and download what you want to keep. It can also take dictation and read answers aloud, and search the web with koboldcpp.
- **[Characters](https://github.com/yjlion/genwell/blob/main/docs/characters.md):** describe someone in a sentence, let Genwell fill in the rest, and draw their portrait. Portraits you do not want can be deleted. Reads and writes SillyTavern character cards.
- **[Roleplay](https://github.com/yjlion/genwell/blob/main/docs/roleplay.md):** talk with one character or a group, and have the scene drawn. Dictate with the microphone, hear each character in a voice of their own, and download the chat. Long chats are summarised automatically.
- **[Comics](https://github.com/yjlion/genwell/blob/main/docs/comics.md):** from an idea to a script, drawn panels and speech bubbles, saved as PDF, CBZ or PNG.
- If you use a paid service or AI Horde for writing, your chats, attached files, characters and comic scripts are sent there too.
- **Jobs:** the button at the top shows what is waiting and what has finished since Genwell started. Stop one job or all of them, try a failed one again, or open its picture.
- **AI Horde** (lite.koboldai.net) can be chosen from the list under **Connection**, without typing its address.
- **Paid services:** draw with OpenAI, Google AI Studio (Gemini), Grok, Qwen, OpenRouter, NanoGPT or Plugsky, or let one of them improve prompts and check pictures while koboldcpp draws. You need your own API key, and [the service charges you](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#paid-services). Writing, drawing and editing have been tried with the real OpenRouter and NanoGPT. The other services have only been tested against imitations, so please [report](https://github.com/yjlion/genwell/issues) what does not work.
- **Free text models:** OpenRouter has some that cost nothing. Tick **Only free text models** to use [only those](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#free-text-models).
- **Choose the text model** too, also when the same service draws and writes, and on AI Horde. A service can use [another model for chats and one for pictures](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#paid-services).
- **[Lorebooks](https://github.com/yjlion/genwell/blob/main/docs/roleplay.md#lorebooks):** Genwell writes down what matters in a roleplay and brings it back when it comes up. It also writes lorebooks for characters, and uses those of imported cards. This has only been tested against an imitation, and takes one more request about every 10 messages.
- **Read about the characters** when you start a roleplay.
- **[Speech from a service](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#speech-from-a-service):** OpenRouter or NanoGPT can read aloud and take dictation, if koboldcpp has no speech models. Genwell reads their real lists of models, but only reading aloud with NanoGPT has been tried for real. The rest, and the free models, have only been tested against an imitation.
- **All NanoGPT image models that draw from words** can be chosen, about 180 instead of 23. Drawing, editing, matching voices and reading aloud have been tried with the real NanoGPT. If you have its subscription, you can list [only the text models in it](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#nanogpt-subscription); this has only been tested against an imitation.
- **[Uncensored and NSFW models](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#uncensored-and-nsfw-models)** are hidden from the lists until you switch them on under **Connection**.
- **Voices that suit the characters:** the text model picks one for each character, unless you choose it yourself.
- **Photo and Magazine** are new styles in Comics. Magazine also changes the look of the pages.
- **Light and dark:** switch in the top bar, or follow the system.
- **Flux 3 klein and MOSS-Image** are recognised and get their own settings. They need koboldcpp 1.124 or later.
- **Tray icon (Windows):** Genwell keeps running when you close its window, and finishes waiting pictures. Click the icon to reopen it, or right-click it to quit. You can switch this off under **Connection**.
- **Start over** empties the prompt in one click, and **Undo** brings it back.
- **One window, one address:** Genwell opens only its own window, and uses `http://127.0.0.1:28417` each time unless another program has that port. You can choose a browser tab instead.
- **Generate right away** plans a set and generates it in one go.
- **LoRAs** can be chosen from a list.
- **Change models** without leaving Genwell, if koboldcpp runs in admin mode.
- **Upscale** makes a larger version of a picture.
- **Your form is kept:** the idea, prompt and planned scenes are still there after closing the window.
- **Your own pictures:** press **Add a picture**, or drop or paste one, then change, paint, check or fix it.
- **Gallery:** search, favourites, and selecting several pictures to delete.
- **Use again** puts an old picture's idea, prompt, shape and seed back in the form. You can also choose a seed yourself.

**Fixed**

- SDXS models drew heads and bodies twice in every shape but Square. Genwell now uses sizes they can handle, and writes prompts that suit them.
- Pictures failed with SD 1.5 models such as picx_real if the prompt had an accent, a degree sign or an emoji.
- SD 1.5 models such as picx_real sometimes drew the subject twice in Wide. Wide pictures are now 768×448 instead of 896×512.
- After you changed your idea, the improved prompt for the old idea was still used.
- Checking forgot earlier changes, so Auto-fix could undo them.
- The gallery loads faster, because thumbnails are kept.
- Fixing an area or editing a picture now uses the picture's LoRAs.
- A single dab of the brush now marks a spot.
- Files are written more safely, and on Linux other users can no longer read a remembered password.

The four new apps have only been tested against a stand-in for the models. This is an early version. It works with real image models, but not every supported model has been tried, so some settings may need tuning. AI Horde support has not been tried against the live service.
