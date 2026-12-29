# Characters

The **Characters** app builds people for your roleplay and comics.

The pictures in these screenshots are test patterns, not the output of an image model.

## Build a character

Press **New character**, describe them in a sentence and press **Fill in the rest**. Genwell only writes what is still empty, so anything you typed stays. **Write** or **Rewrite** beside a field does just that one, and **Undo** brings the old text back.

![A character with four portraits to choose from](screenshots/characters.png)

**Looks** matters most for pictures: it goes into every picture of this character. Keep it to what can be seen, such as age, build, hair, face and clothes. English works best, because image models understand it best.

This needs a text model. Without one, you can fill in everything yourself.

## Draw a portrait

Choose an art style, press **Draw 4 portraits**, and pick the one you like. Open it to change, fix or paint it like any other picture.

**Use my own picture** takes one of yours instead. With a vision model, **Describe looks from it** then fills in **Looks**.

**Delete** under a portrait deletes it with all its changed versions. If it was the one in use, another takes its place.

## Give them a voice

Choose a **Voice** at the end of the page. It reads their messages aloud in [Roleplay](roleplay.md#speak-and-listen). Every voice model has its own voices, so choose again after changing it.

## Will they look the same every time?

That depends on the image model. Models that can edit pictures (Kontext, Qwen Image Edit, Flux 2, Flux 3 klein, paid services) are shown the portrait, which keeps faces closer. Others only read the **Looks** text, so faces vary from picture to picture.

## Character cards

**Import a card** reads character cards from SillyTavern and similar programs, as PNG or JSON. **Export card** makes a PNG with the portrait, which those programs can open. **Export as JSON** leaves the portrait out.

Genwell does not use lorebooks, alternative system prompts or other extras in a card. It keeps them, and puts them back when you export the card.
