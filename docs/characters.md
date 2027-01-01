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

**Delete** under a portrait moves it to the [trash](using-genwell.md#undo-and-trash) with all its changed versions. If it was the one in use, another takes its place.

## Give them a voice

Their messages can be read aloud in [Roleplay](roleplay.md#speak-and-listen). With **Match automatically**, the text model picks a voice that suits them the first time they speak, going by their description, personality and looks. The choice is then kept and shown in the list. Genwell chooses again when you change who they are, or use another voice model.

You can also choose a **Voice** yourself, at the end of the page. Yours always comes first, unless the voice model in use does not have it.

Matching takes one short request to the text model, which a paid service charges for. It can only go by the names of the voices, so it guesses better when these say something, like those of Kokoro.

## Will they look the same every time?

That depends on the image model. Models that can edit pictures (Kontext, Qwen Image Edit, Flux 2, Flux 3 klein, paid services) are shown the portrait, which keeps faces closer. Others only read the **Looks** text, so faces vary from picture to picture.

## Character cards

**Import a card** reads character cards from SillyTavern and similar programs, as PNG or JSON. **Export card** makes a PNG with the portrait, which those programs can open. **Export as JSON** leaves the portrait out.

## Lorebook

![An entry of a lorebook, with its keywords and what is true](screenshots/lorebook.png)

**Add an entry** at the end of the page to write down a fact about their world, with the keywords that bring it up. [Roleplay](roleplay.md#lorebooks) then tells it to the text model when it matters. **Always tell** does so in every message.

**Write some entries** has the text model make up about eight, from the description above. Change or remove what you do not like. Nothing is written unless you press it.

Lorebooks in cards are read as SillyTavern and the card format describe them: several keywords, further conditions, `/patterns/` and entries that bring up others. Genwell cannot use patterns that look ahead or behind, and says so. It leaves out probabilities, timers and where in the prompt an entry should go, but keeps them for exporting.

Genwell does not use alternative system prompts or other extras in a card. It keeps them, and puts them back when you export the card.
