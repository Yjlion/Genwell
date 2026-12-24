# Using Genwell

The pictures in these screenshots are test patterns, not the output of an image model.

## Improve a prompt

Type your idea, choose a shape and how many pictures you want, then press **Generate**. To have it rewritten first, press **Improve my prompt**. The rewrite suits the loaded image model: tags for some, sentences for others.

You can edit the rewrite, or switch back to **My own words**. **Keep out of the picture** is the negative prompt. It is hidden for models that ignore it.

![An idea and its improved prompt](screenshots/improve.png)

## Make a set

- **Variations** change what you choose, such as the lighting.
- **Sequence** plans scenes in order, with the same characters and style.

Genwell shows every prompt before it generates anything. Change, add or remove any of them.

![Three planned scenes with editable prompts](screenshots/plan.png)

In a sequence, characters can still drift between scenes, because most models draw each picture separately.

![The finished sequence, with the result of each check](screenshots/gallery.png)

## Check pictures

With **Check pictures** on, the vision model compares each picture with your request and looks for mistakes. Open a picture to see what it found.

Vision models miss things, small ones especially. "No issues found" means that no mistake was spotted, not that there is none.

![One issue found, with a suggested fix](screenshots/problem.png)

## Fix mistakes

Press **Fix** to use the suggestion. You can edit it first.

| Situation | What Fix does |
|---|---|
| The model can edit pictures (Kontext, Qwen Image Edit, Flux 2) | Tells it what to change |
| A small flaw in one place | Redraws only that area, enlarged, and blends it in |
| Something missing or wrong overall | Rewrites the prompt and tries again with the same seed |

**Auto-fix**, in the top bar, does this without asking, at most twice per picture.

### Paint an area

If a flaw was missed, press **Paint an area to redo**, paint over it, and describe what should be there. **Change something** takes a request in words, such as "make it night".

![Painting over an area to redo](screenshots/paint.png)

### Compare versions

Every fix makes a new version, and earlier ones are always kept. **Before and after** shows the two with a line you can drag.

![Before and after, side by side](screenshots/before-after.png)
