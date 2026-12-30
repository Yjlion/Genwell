# Roleplay

The **Roleplay** app lets you talk with your [characters](characters.md). It needs a text model. For ordinary questions, use [Chat](chat.md).

The pictures in these screenshots are test patterns, not the output of an image model.

## Talk with someone

Press **New chat** and choose a character. Enter sends your message, and Shift+Enter starts a new line.

![A chat with a character, with a drawn scene in it](screenshots/roleplay.png)

- **Stop** ends an answer and keeps what was written so far.
- **Regenerate** writes the last answer again. The arrows go back to earlier ones.
- **Edit** changes any message, yours or theirs. The character then remembers it that way.

An answer keeps being written if you switch to another app or close the window while Genwell stays in the tray.

**About you** gives you a name and a description. Every character knows it, and it can be made up. Set your name first: characters call you "You" until then, and a greeting that is already in a chat does not change.

## Groups

Choose several characters for a group. With **Take turns**, each of them answers your message once and then waits for you. Without it, you choose who speaks next. A group never keeps talking by itself. You can add or remove characters later, under **Chat settings**.

## Draw the scene

**Draw this scene** puts a picture of the moment into the chat. It needs an image model too. Choose the art style under **Chat settings**.

## Speak and listen

These need [speech models in koboldcpp](getting-started.md#loras-sound-web-search-and-changing-models) or a [service for speech](getting-started.md#speech-from-a-service).

- The **microphone** beside the message box writes down what you say, so that you can correct it before sending.
- **Read aloud** speaks a message.
- **Read replies aloud**, under **Chat settings**, speaks every new reply. In a group, one is read after the other. Press pause to stop.

Each character gets [a voice that suits them](characters.md#give-them-a-voice), and in a group Genwell tries to give each a different one. You can choose another under **Characters**. The voice under **Chat settings** is used when there is no text model to choose one.

## Download

**Download chat** saves the conversation as a Markdown file, with the situation at the top. It mentions pictures, but does not contain them.

## Long chats

A model can only take in so much text at once. When a chat gets too long, Genwell summarises the older messages. You can read and correct the summary under **Chat settings**, in **What they remember**. Your messages all stay in the chat.
