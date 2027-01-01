# Getting started

## Download

Get one file from [Releases](https://github.com/yjlion/genwell/releases):

- **Windows:** `genwell.exe`. Windows may warn that it is unknown, because it is not signed: choose *More info*, then *Run anyway*.
- **Linux:** `genwell-linux-x64`. Make it executable first: `chmod +x genwell-linux-x64`.

There is nothing to install. It runs from any folder or a USB disk, and keeps pictures, characters, chats, comics and settings in `genwell-data` beside it. If that folder is read-only, it uses your user folder instead.

The window uses Edge, Chrome, Chromium or Brave, whichever you have. Without one, Genwell opens in a tab of your default browser. To always use a tab, click the model name at the top right and change **Open Genwell in** under **General**.

Its address is `http://127.0.0.1:28417`, or the next free port if another program uses that one. A bookmark works while Genwell is running, in any browser that Genwell has opened before.

### If your antivirus reports a virus

This is different from the "unknown" warning above. New, unsigned programs are sometimes reported by mistake, but do not assume so, and do not allow the file yet:

1. Check that you have the original file. In PowerShell, run `Get-FileHash .\genwell.exe` in its folder and compare the result with `SHA256SUMS.txt` on the [release page](https://github.com/yjlion/genwell/releases). If they differ, delete the file.
2. If they match, [send the file to Microsoft](https://www.microsoft.com/wdsi/filesubmission) as incorrectly detected, and [open an issue](https://github.com/yjlion/genwell/issues) with the name of the detection.
3. Wait for Microsoft's answer before running it.

## Set up koboldcpp

1. Choose an image model under **Image Gen**.
2. To improve prompts, build characters, chat and write comics, choose a text model too.
3. To check pictures, use a text model that supports vision, with its matching **mmproj** file.
4. Launch koboldcpp, then Genwell. It connects to `http://127.0.0.1:5001` by itself.

Only the image model is required. To see what Genwell found, and what is missing, click the model name at the top right.

## LoRAs, sound, web search and changing models

These are optional, and are set in koboldcpp before it starts:

| To | Give koboldcpp | Option |
|---|---|---|
| Choose LoRAs in Genwell | a folder of image LoRAs | `--sdlora <folder>` |
| Upscale without changing details | an ESRGAN upscaling model | `--sdupscaler <file>` |
| Dictate in Chat and Roleplay, or use sound in Chat | a speech-to-text model, such as Whisper | `--transcribemodel <file>` |
| Have answers and roleplay read aloud | a text-to-speech model | `--ttsmodel <file>` |
| Search the web in Chat | nothing more | `--websearch` |
| Change models from Genwell | admin mode, and a folder of saved settings files (`.kcpps`) | `--admin --admindir <folder>` |

To change models, click the model name at the top right and choose under **Change models**. If koboldcpp has an admin password (`--adminpassword`), Genwell asks for it. Save a settings file for each combination of image and text model you use. Anyone who can reach a koboldcpp in admin mode without a password can change its models too.

If you have no speech models, an [online service](#speech-from-a-service) can read aloud and take dictation instead.

## Light or dark

Genwell follows your system. The half-filled circle in the top bar switches between light and dark. To follow the system again, click the model name at the top right and choose **General**, then **Like the system** under **Colours**.

## The five apps

Genwell opens with a choice of apps, and next time with the one you used last. The name **Genwell** at the top leads back here.

![The home screen with the five apps](screenshots/home.png)

Next: [make a picture](using-genwell.md), [ask something](chat.md), [build a character](characters.md), [talk with them](roleplay.md) or [make a comic](comics.md).

## Use another address

Click the model name at the top right and enter the address. Other PCs on your network and `https://` tunnels work, with or without a password.

If you tick **Remember the password**, it and any admin password are stored unencrypted in Genwell's folder.

## AI Horde

To draw without a graphics card of your own, click the model name at the top right and choose **lite.koboldai.net (AI Horde)** under **Draw with**. You can then choose the image model, and under **Writing** the text model, from what volunteers offer at that moment. An AI Horde key is optional, and shortens the wait.

lite.koboldai.net has no server of its own: it runs on AI Horde, a network of volunteers' PCs. Prompts, chats, attached files and pictures sent there are **not private**, so Genwell asks first.

## Your own text server

Ollama, LM Studio, llama.cpp and other programs with an OpenAI-compatible interface can write and check. Click the model name at the top right, then choose **Your own server**:

- under **Writing**, if koboldcpp or a service draws
- under **Drawing**, as **Nothing, only write with my own server**, if you want Chat, Characters and Roleplay without pictures

![Your own server under Connection](screenshots/own-server.png)

Enter its address. These are the usual ones on the same PC:

| Program | Address |
|---|---|
| Ollama | `http://localhost:11434` |
| LM Studio | `http://localhost:1234` |
| llama.cpp | `http://localhost:8080` |

Genwell asks the server which models it has, whether they can look at pictures, and how much text they can take in. If it does not say, tick **This model can look at pictures** yourself. Genwell then assumes a short memory of 4,096 tokens.

If you use Ollama, give it more memory than it uses by default, for example by starting it with `OLLAMA_CONTEXT_LENGTH=16384`. Otherwise long chats are forgotten sooner.

A server on another computer gets your prompts, chats and pictures, so Genwell asks first. It sends a key only over `https://` or within your own network, and never to a new address.

## Paid services

Instead of a model on your own PC, Genwell can use **OpenAI**, **Google AI Studio (Gemini)**, **Grok**, **Qwen**, **OpenRouter**, **NanoGPT** or **Plugsky**. Click the model name at the top right. There is a tab for each kind of work:

- **Drawing:** what makes and edits the pictures.
- **Writing:** what writes prompts, characters, chat replies and comic scripts, and looks for mistakes. With a small graphics card, you can draw with koboldcpp and leave this to a service.
- **Speech:** what reads aloud and takes dictation, see [below](#speech-from-a-service).

Once connected, you can choose the **Image model** under **Drawing** and the **Text model** under **Writing**. A service that draws also writes, unless you choose another one. Type a part of the name to search a long list. Some text models cannot look at pictures, and the list says which.

Under **Writing**, you can use up to three text models of the same service, each for what it does best:

- **Text model:** writes prompts, characters, comic scripts, summaries and lorebooks.
- **Chat model:** writes the replies in Chat and Roleplay.
- **Picture model:** gets every request with a picture in it. It checks pictures, describes them, and answers in Chat while one of the latest pictures is shown to it. Only models that can look at pictures are listed. Without one, checking is off if the text model cannot see.

The last two are **Same as the text model** until you choose others. If a model you chose is no longer offered, or is not free or in your subscription when you asked for only those, the text model takes over its work. koboldcpp and your own text server use one text model for everything.

You need an **API key** from your account with the service. For Gemini, make one in [Google AI Studio](https://aistudio.google.com/). Qwen keys only work in the region they were made in, so choose that too. OpenAI may ask you to verify your organization before you can use its image models.

- **OpenRouter** gives access to models of many companies with one key. Genwell lists the image models that can both draw and edit, and all text models. Some of them are [free](#free-text-models).
- **NanoGPT** also gives access to models of many companies with one key, paid from a balance or partly by a [subscription](#nanogpt-subscription). Genwell lists every image model that draws from words. Tools such as upscalers and background removers are left out. Many models there only read words: they cannot change a picture or be shown a portrait, so a fix draws the whole picture again and faces vary more.
- **Plugsky** is a subscription with a free plan. The free plan has a daily limit, and can write and check but not draw. When Plugsky edits or draws characters, it sees only one picture, so it knows what only one of them looks like.

### Free text models

OpenRouter has text models that cost nothing, and which ones changes from day to day. Tick **Only free text models** under **Writing** to see only those. Genwell reads the list again every few hours. **openrouter/free** picks one for you each time. If the model you chose stops being free, Genwell goes back to **openrouter/free**, never to one that costs money.

- You still need an API key. OpenRouter allows about 20 free requests a minute and 50 a day, or 1,000 a day once you have bought 10 credits. It can change these limits.
- Companies that offer free models may keep what you send, and train on it.
- OpenRouter has no free image models, so pictures still cost money when it draws them. You can draw with koboldcpp and only write with OpenRouter.

### NanoGPT subscription

NanoGPT has no free models, but its subscription includes many text models. If you have one, tick **Only text models in my subscription** to see only those. Genwell then never changes to one outside it by itself. Pictures and speech still cost money, and past the limits of your subscription NanoGPT may charge your balance.

### Uncensored and NSFW models

These are hidden from the lists of models at first, and the list says how many. Tick **Show uncensored and NSFW models** in **Connection**, under **General**, to see them. They may write or draw things for adults, even unasked.

Genwell goes by what the service says and by the name of the model, so it may miss some. NanoGPT also marks some well-known image models because they allow such pictures. The switch only changes the lists: it does not make a model stricter or less strict. A model you already use stays in the list.

### Speech from a service

In **Connection**, under **Speech**, choose OpenRouter or NanoGPT to have messages read aloud and to dictate, whatever draws and writes. Then choose a voice model and a dictation model. With **No dictation**, the microphone is not shown.

On OpenRouter, **Only free voices** uses voice models that cost nothing. It has no free dictation models, so dictation is off until you choose one.

### Cost, privacy and limits

**Cost.** Except for free models, the service charges your account for every picture, chat reply, check, piece of writing, message read aloud and dictation. With Plugsky they count towards your plan instead. A long chat costs more for each reply, because the conversation is sent again every time. A subscription to ChatGPT, Gemini or Grok normally does not cover this. Set a spending limit with the service if it offers one. Genwell helps to avoid surprises:

- **Check pictures** and **Auto-fix** are switched off when you choose a service for checking. You can switch them back on.
- In Roleplay, Genwell only [adds to a lorebook by itself](roleplay.md#lorebooks) if you switch that on for a chat. It then takes one more request about every 10 messages.
- A request that may already have been charged is never repeated by itself, except that an improved prompt, plan or check with an unreadable answer is asked for once more. Stopping a picture may not stop the charge.

- **Costs**, in **Connection** under **General**, shows what was used today and this month. Only OpenRouter says what a request costs. For the others, Genwell counts the requests.
- With a **Daily limit in dollars**, waiting pictures and checks that cost money stay where they are until midnight, or until you raise the limit. Chats are not stopped, and a picture that has begun can go slightly over. It counts only costs that Genwell is told, so set a limit with the service too.

**Privacy.** Your prompts, chats, characters and comic scripts, and the pictures you edit, fix or check, are sent to the service. So are the pictures and the text of the files you attach in Chat, the words of attached sound, and what a web search found. A service that writes also gets the description of a character when it chooses their voice. A service for speech gets the messages it reads aloud, what you dictate and the sounds you attach. OpenRouter and NanoGPT pass them on to the company behind the model you choose. Portraits are sent too when it draws those characters. Sequences also send their first picture, so that the others match it. Genwell asks before you use each service for the first time.

Genwell also tells OpenRouter its own name and website with each request, so OpenRouter counts what you use in its [public app rankings](https://openrouter.ai/apps). The rankings show totals for Genwell, not who used it or what was sent.

**Your key** is sent only to that service. If you tick **Remember the key**, it is stored unencrypted in Genwell's folder. Otherwise Genwell asks for it again after a restart.

**Limits.** Services ignore LoRAs and negative prompts, and Genwell cannot upscale with them. Only Qwen and some models on OpenRouter and NanoGPT use the seed. Gemini, Grok, OpenRouter, NanoGPT and Plugsky have a few fixed shapes and sizes.

## Close the window

On Windows, Genwell keeps running in the system tray when you close its window, and finishes pictures that are waiting. Click its icon to open it again. Right-click the icon for the pictures folder or to **Quit**. Windows may hide the icon behind the **^** arrow on the taskbar.

To quit whenever the window closes, open **Connection** (the model name in the top bar), choose **General** and switch off **Keep running in the tray when the window is closed**.

On Linux, closing the window always quits.

Pictures that were still waiting when Genwell quit are kept. The next time, choose **Continue** or **Discard**; nothing starts by itself. If a paid service was already working on one, it is listed as failed instead, because it may have been charged. **Try again** sends it once more.

## Back up and move

In **Connection**, under **General**, **Save a backup** puts all pictures, characters, chats and comics into one file, with the descriptions of yourself. Passwords, API keys, the trash and waiting pictures are left out. Anyone who has the file can read your chats.

**Restore a backup** adds what is in such a file, on this PC or another. Nothing that is already there is replaced, so you can safely do it twice.

You can also copy the whole `genwell-data` folder while Genwell is closed. That includes everything, also any keys you had it remember.

## Options

```
genwell --data <folder>   keep pictures and settings somewhere else
genwell --port <number>   use another port
genwell --no-window       print the address instead of opening a window
```
