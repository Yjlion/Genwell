# Chat

The **Chat** app answers questions, like other AI chats. It uses the text model you have connected: koboldcpp, [your own server](getting-started.md#your-own-text-server), AI Horde or a [paid service](getting-started.md#paid-services). To talk with your characters, use [Roleplay](roleplay.md).

The pictures and answers in these screenshots come from a stand-in, not from real models.

## Ask something

Type a message and press Enter. Shift+Enter starts a new line.

![A question with a picture and two files attached, and a formatted answer](screenshots/chat.png)

- **Stop** ends an answer and keeps what was written so far.
- **Regenerate** writes the last answer again. The arrows go back to earlier ones.
- **Edit** changes your message. **Save and ask again** then moves everything after it to the trash and writes a new answer.

**Chat settings** has the title and the **Instructions**, such as "Answer briefly, in plain words". They count for that chat only.

When a chat gets too long for the model, the oldest messages are left out, and long files are shortened. Genwell says so under the answer. The model sees only the four newest pictures.

## Attach files

Press **Attach**, or drop or paste files. A message can have 10 files.

| File | What it needs |
|---|---|
| Pictures | a text model with vision |
| Text, code, CSV, JSON, Markdown, PDF and Word (`.docx`) | nothing more. Only the text is read, not the pictures inside |
| Sound, up to 10 minutes | a speech-to-text model in koboldcpp, a service for speech, or a text model that can hear |

A document can have 20 MB, and all files in a message together 45 MB. A scanned PDF has no text to read, so attach pictures of its pages instead. Video is not supported.

## Draw

Switch on **Draw** and describe a picture. Attach one picture to change that one instead. Click a picture to open it large, with the same tools as in [Images](using-genwell.md).

## Speak and listen

These need [speech models in koboldcpp](getting-started.md#loras-sound-web-search-and-changing-models) or a [service for speech](getting-started.md#speech-from-a-service).

- The **microphone** writes down what you say, so that you can correct it before sending.
- **Record** attaches a recording. A model in koboldcpp that can hear gets the sound itself. Otherwise it is written down first, and you see the words.
- **Read aloud** speaks an answer. Choose the voice under **Chat settings**.

The microphone is only on while you see **Recording**.

## Search the web

Switch on **Search the web** before sending. The model writes a search from your question, koboldcpp runs it, and the answer lists its sources. It stays on until you switch it off. koboldcpp must be started with `--websearch`.

The search goes from koboldcpp to DuckDuckGo, and koboldcpp then opens the pages it found. Those sites see the internet address of the PC koboldcpp runs on. Answers can still be wrong, so check the sources.

## Search

**Search in chats**, above the list, looks through all chats in Chat and Roleplay. It finds messages that have every word you type, and chats with those words in their title. Choose a result to go to that message. If a message has several versions, only the one shown counts.

## Download

- **Download chat** saves the conversation as a Markdown file. It mentions pictures and files, but does not contain them.
- Pictures, attached documents, blocks of code and answers read aloud have their own download button or link.

Deleting a chat moves it to the [trash](using-genwell.md#undo-and-trash), with its pictures and files.
