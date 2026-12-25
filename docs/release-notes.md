**Windows:** download `genwell.exe` and double-click it.
**Linux:** download `genwell-linux-x64`, make it executable (`chmod +x genwell-linux-x64`) and start it.

It is one file. Put it in any folder or on a USB disk; pictures and settings go in `genwell-data` beside it. Start [koboldcpp](https://github.com/LostRuins/koboldcpp) with an image model first. To improve prompts and check pictures, also load a text model with vision and its mmproj file.

Windows may warn that the program is unknown, because it is not signed. Choose *More info*, then *Run anyway*. If your antivirus reports a virus instead, do not run it: [follow these steps](https://github.com/yjlion/genwell/blob/main/docs/getting-started.md#if-your-antivirus-reports-a-virus).

This is an early version. It has been tested automatically against a stand-in for koboldcpp, not yet with real image models, so the settings chosen for each model may need tuning. AI Horde support has not been tried against the live service.
