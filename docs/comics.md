# Comics

The **Comics** app takes you from an idea to finished pages.

The pictures in these screenshots are test patterns, not the output of an image model.

## Write the script

Press **New comic** and say what it is about. Add characters from your own [Characters](characters.md), or let the script invent them. Choose an art style and the number of pages, then press **Write the script**.

![The script of a comic, page by page](screenshots/script.png)

Change anything you like before drawing. **Write a new script** starts again. Without a text model, add pages and describe the panels yourself.

## Draw the pages

**Draw everything** draws every panel that has no picture yet. You can also draw one page or one panel at a time.

![A comic page with four panels and speech bubbles](screenshots/comics.png)

- Choose a **Layout** for each page, with one to six panels.
- Click a panel to change what it shows, who is in it, or its view, then draw it again.
- Drag a picture to move it inside its panel.
- Click the picture on the left to [check, fix or paint it](using-genwell.md#fix-mistakes), or to go back to an earlier version.

[Faces vary](characters.md#will-they-look-the-same-every-time) between panels with some image models.

## Undo

The arrows above the page undo and redo, as do `Ctrl+Z` and `Ctrl+Shift+Z`. A whole drag is one step, and so is a new script. A deleted page comes back with its pictures. Genwell remembers the last 100 steps until you close the comic. While you type in a field, the keys undo only what you typed there.

## Read from right to left

For manga, tick **Read from right to left** under **Story**. The panels of every page then change sides, a new script is written for this order, and PDF and CBZ files tell the reader app. Not every reader app follows that. Bubbles you already have stay where they are in their panel, so set this before you write the script if you can.

## Photo and magazine

With the art style **Photo**, the panels look like stills from a film. **Magazine** asks for glossy, well-lit photos and also changes the pages: no black borders, plain lettering, captions instead of speech bubbles, and a cover that fills the page with a large title. The script then tells the story in captions, without dialogue.

**Page look** changes only the pages, so you can put a drawn comic in a magazine, or photos in a comic book. Nothing is drawn again. Bubbles you already have show as captions in a magazine, and are bubbles again when you change back. Only a new script leaves out what they say. How real the photos look depends on the image model.

## Speech bubbles

Genwell adds the lettering itself, because image models garble text. There is speech, thought, shout, caption and title. Drag a bubble to move it, and drag the dot at the end of its tail to whoever is speaking. The arrow keys work too. A [magazine](#photo-and-magazine) has only captions and titles.

## Export

**Export** saves the whole comic in the `exports` folder in `genwell-data`:

- **PDF** to read, print or send
- **CBZ** for comic book readers
- **PNG pages**, a folder with one picture for each page
- **Webtoon**, one long strip for reading on a phone, with all panels under each other

The strip is cut into JPEG pictures of 800 × 1280 pixels, small enough for Webtoon. A long comic is split into folders `part-1`, `part-2` and so on, each small enough for one episode. The limits are those Webtoon had when this was written.

Panels are always rectangles.
