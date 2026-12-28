# Getting started

## Download

Get one file from [Releases](https://github.com/yjlion/genwell/releases):

- **Windows:** `genwell.exe`. Windows may warn that it is unknown, because it is not signed: choose *More info*, then *Run anyway*.
- **Linux:** `genwell-linux-x64`. Make it executable first: `chmod +x genwell-linux-x64`.

There is nothing to install. It runs from any folder or a USB disk, and keeps pictures, characters, chats, comics and settings in `genwell-data` beside it. If that folder is read-only, it uses your user folder instead.

The window uses Edge, Chrome, Chromium or Brave, whichever you have. Without one, Genwell opens in a tab of your default browser. To always use a tab, click the model name at the top right and change **Open Genwell in**.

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
| Dictate, or use sound in Chat | a speech-to-text model, such as Whisper | `--transcribemodel <file>` |
| Have answers read aloud | a text-to-speech model | `--ttsmodel <file>` |
| Search the web in Chat | nothing more | `--websearch` |
| Change models from Genwell | admin mode, and a folder of saved settings files (`.kcpps`) | `--admin --admindir <folder>` |

To change models, click the model name at the top right and choose under **Change models**. If koboldcpp has an admin password (`--adminpassword`), Genwell asks for it. Save a settings file for each combination of image and text model you use. Anyone who can reach a koboldcpp in admin mode without a password can change its models too.

## The five apps

Genwell opens with a choice of apps, and next time with the one you used last. The name **Genwell** at the top leads back here.

![The home screen with the five apps](screenshots/home.png)

Next: [make a picture](using-genwell.md), [ask something](chat.md), [build a character](characters.md), [talk with them](roleplay.md) or [make a comic](comics.md).

## Use another address

Click the model name at the top right and enter the address. Other PCs on your network and `https://` tunnels work, with or without a password.

If you tick **Remember the password**, it and any admin password are stored unencrypted in Genwell's folder.

## AI Horde

To draw without a graphics card of your own, click the model name at the top right and choose **lite.koboldai.net (AI Horde)** under **Draw with**. An AI Horde key is optional, and shortens the wait.

lite.koboldai.net has no server of its own: it runs on AI Horde, a network of volunteers' PCs. Prompts, chats, attached files and pictures sent there are **not private**, so Genwell asks first.

## Paid services

Instead of a model on your own PC, Genwell can use **OpenAI**, **Google AI Studio (Gemini)**, **Grok**, **Qwen**, **OpenRouter** or **Plugsky**. Click the model name at the top right and choose:

- **Draw with:** what makes and edits the pictures.
- **Improve and check with:** what writes prompts, characters, chat replies and comic scripts, and looks for mistakes. With a small graphics card, you can draw with koboldcpp and leave this to a service.

You need an **API key** from your account with the service. For Gemini, make one in [Google AI Studio](https://aistudio.google.com/). Qwen keys only work in the region they were made in, so choose that too. OpenAI may ask you to verify your organization before you can use its image models.

- **OpenRouter** gives access to models of many companies with one key. Genwell lists the image models that can both draw and edit, and the text models that can look at pictures.
- **Plugsky** is a subscription with a free plan. The free plan has a daily limit, and can write and check but not draw. When Plugsky edits or draws characters, it sees only one picture, so it knows what only one of them looks like.

**Cost.** The service charges your account for every picture, chat reply, check and piece of writing. With Plugsky they count towards your plan instead. A long chat costs more for each reply, because the conversation is sent again every time. A subscription to ChatGPT, Gemini or Grok normally does not cover this. Set a spending limit with the service if it offers one. Genwell helps to avoid surprises:

- **Check pictures** and **Auto-fix** are switched off when you choose a service for checking. You can switch them back on.
- A request that may already have been charged is never repeated by itself, except that an improved prompt, plan or check with an unreadable answer is asked for once more. Stopping a picture may not stop the charge.

**Privacy.** Your prompts, chats, characters and comic scripts, and the pictures you edit, fix or check, are sent to the service. So are the pictures and the text of the files you attach in Chat, the words of attached sound, and what a web search found. OpenRouter passes them on to the company behind the model you choose. Portraits are sent too when it draws those characters. Sequences also send their first picture, so that the others match it. Genwell asks before you use each service for the first time.

**Your key** is sent only to that service. If you tick **Remember the key**, it is stored unencrypted in Genwell's folder. Otherwise Genwell asks for it again after a restart.

**Limits.** Services ignore LoRAs and negative prompts, and Genwell cannot upscale with them. Only Qwen and some models on OpenRouter use the seed. Gemini, Grok, OpenRouter and Plugsky have a few fixed shapes and sizes.

## Close the window

On Windows, Genwell keeps running in the system tray when you close its window, and finishes pictures that are waiting. Click its icon to open it again. Right-click the icon for the pictures folder or to **Quit**. Windows may hide the icon behind the **^** arrow on the taskbar.

To quit whenever the window closes, open **Connection** (the model name in the top bar) and switch off **Keep running in the tray when the window is closed**.

On Linux, closing the window always quits.

## Options

```
genwell --data <folder>   keep pictures and settings somewhere else
genwell --port <number>   use another port
genwell --no-window       print the address instead of opening a window
```
