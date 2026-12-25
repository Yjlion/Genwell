# Getting started

## Download

Get one file from [Releases](https://github.com/yjlion/genwell/releases):

- **Windows:** `genwell.exe`. Windows may warn that it is unknown, because it is not signed: choose *More info*, then *Run anyway*.
- **Linux:** `genwell-linux-x64`. Make it executable first: `chmod +x genwell-linux-x64`.

There is nothing to install. It runs from any folder or a USB disk, and keeps pictures and settings in `genwell-data` beside it. If that folder is read-only, it uses your user folder instead.

The window uses Edge, Chrome, Chromium or Brave, whichever you have. Without one, Genwell opens in a tab of your default browser.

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

Next: [make your first picture](using-genwell.md).

## Use another address

Click the model name at the top left and enter the address. Other PCs on your network and `https://` tunnels work, with or without a password.

If you tick **Remember the password**, it is stored unencrypted in Genwell's folder.

## AI Horde

`https://lite.koboldai.net/` also works, but it has no server of its own: it runs on AI Horde, a network of volunteers' PCs. Prompts and pictures sent there are **not private**, so Genwell asks first.

## Options

```
genwell --data <folder>   keep pictures and settings somewhere else
genwell --no-window       print the address instead of opening a window
```
