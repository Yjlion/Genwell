# Getting started

## Download

Get one file from [Releases](https://github.com/yjlion/genwell/releases):

- **Windows:** `genwell.exe`. Windows may warn that it is unknown, because it is not signed: choose *More info*, then *Run anyway*.
- **Linux:** `genwell-linux-x64`. Make it executable first: `chmod +x genwell-linux-x64`.

There is nothing to install. It runs from any folder or a USB disk, and keeps pictures and settings in `genwell-data` beside it. If that folder is read-only, it uses your user folder instead.

The window uses Edge, Chrome, Chromium or Brave, whichever you have. Without one, Genwell opens in a tab of your default browser. To always use a tab, click the model name at the top left and change **Open Genwell in**.

Its address is `http://127.0.0.1:28417`, or the next free port if another program uses that one. A bookmark works while Genwell is running, in any browser that Genwell has opened before.

### If your antivirus reports a virus

This is different from the "unknown" warning above. New, unsigned programs are sometimes reported by mistake, but do not assume so, and do not allow the file yet:

1. Check that you have the original file. In PowerShell, run `Get-FileHash .\genwell.exe` in its folder and compare the result with `SHA256SUMS.txt` on the [release page](https://github.com/yjlion/genwell/releases). If they differ, delete the file.
2. If they match, [send the file to Microsoft](https://www.microsoft.com/wdsi/filesubmission) as incorrectly detected, and [open an issue](https://github.com/yjlion/genwell/issues) with the name of the detection.
3. Wait for Microsoft's answer before running it.

## Set up koboldcpp

1. Choose an image model under **Image Gen**.
2. To improve prompts and plan sets, choose a text model too.
3. To check pictures, use a text model that supports vision, with its matching **mmproj** file.
4. Launch koboldcpp, then Genwell. It connects to `http://127.0.0.1:5001` by itself.

Only the image model is required. To see what Genwell found, and what is missing, click the model name at the top left.

## LoRAs, upscaler and changing models

These are optional, and are set in koboldcpp before it starts:

| To | Give koboldcpp | Option |
|---|---|---|
| Choose LoRAs in Genwell | a folder of image LoRAs | `--sdlora <folder>` |
| Upscale without changing details | an ESRGAN upscaling model | `--sdupscaler <file>` |
| Change models from Genwell | admin mode, and a folder of saved settings files (`.kcpps`) | `--admin --admindir <folder>` |

To change models, click the model name at the top left and choose under **Change models**. If koboldcpp has an admin password (`--adminpassword`), Genwell asks for it. Save a settings file for each combination of image and text model you use. Anyone who can reach a koboldcpp in admin mode without a password can change its models too.

Next: [make your first picture](using-genwell.md).

## Use another address

Click the model name at the top left and enter the address. Other PCs on your network and `https://` tunnels work, with or without a password.

If you tick **Remember the password**, it and any admin password are stored unencrypted in Genwell's folder.

## AI Horde

`https://lite.koboldai.net/` also works, but it has no server of its own: it runs on AI Horde, a network of volunteers' PCs. Prompts and pictures sent there are **not private**, so Genwell asks first.

## Paid services

Instead of a model on your own PC, Genwell can use **OpenAI**, **Gemini**, **Grok** or **Qwen**. Click the model name at the top left and choose:

- **Draw with:** what makes and edits the pictures.
- **Improve and check with:** what writes prompts, plans sets and looks for mistakes. With a small graphics card, you can draw with koboldcpp and leave this to a service.

You need an **API key** from your account with the service. Qwen keys only work in the region they were made in, so choose that too. OpenAI may ask you to verify your organization before you can use its image models.

**Cost.** The service charges your account for every picture, improved prompt, plan and check. A subscription to ChatGPT, Gemini or Grok normally does not cover this. Set a spending limit with the service if it offers one. Genwell helps to avoid surprises:

- **Check pictures** and **Auto-fix** are switched off when you choose a service for checking. You can switch them back on.
- A request that may already have been charged is never repeated by itself, except that an improved prompt, plan or check with an unreadable answer is asked for once more. Stopping a picture may not stop the charge.

**Privacy.** Your prompts, and the pictures you edit, fix or check, are sent to the service. Sequences also send their first picture, so that the others match it. Genwell asks before you use each service for the first time.

**Your key** is sent only to that service. If you tick **Remember the key**, it is stored unencrypted in Genwell's folder. Otherwise Genwell asks for it again after a restart.

**Limits.** Services ignore LoRAs and negative prompts, and Genwell cannot upscale with them. Only Qwen uses the seed. Gemini and Grok have a few fixed shapes and sizes.

## Options

```
genwell --data <folder>   keep pictures and settings somewhere else
genwell --port <number>   use another port
genwell --no-window       print the address instead of opening a window
```
