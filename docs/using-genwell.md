# Images

The **Images** app turns an idea into pictures, looks them over for mistakes and fixes them.

The pictures in these screenshots are test patterns, not the output of an image model.

## Improve a prompt

Type your idea, choose a shape and how many pictures you want, then press **Generate**. To have it rewritten first, press **Improve my prompt**. The rewrite suits the loaded image model: tags for some, sentences for others.

You can edit the rewrite, or switch back to **My own words**. **Keep out of the picture** is the negative prompt. It is hidden for models that ignore it.

![An idea and its improved prompt](screenshots/improve.png)

**Start over**, above your idea, empties the idea, the improved prompt, the negative prompt, the seed and any planned pictures. Shape, number of pictures and LoRAs stay. **Undo** brings everything back until you type something new.

## Choose LoRAs

Open **LoRAs** in the form, choose one and set its strength. This works if [koboldcpp has a folder of them](getting-started.md#loras-upscaler-and-changing-models). A LoRA only works with the kind of model it was made for.

## Make a set

- **Variations** change what you choose, such as the lighting.
- **Sequence** plans scenes in order, with the same characters and style.

Genwell shows every prompt before it generates anything. Change, add or remove any of them.

![Three planned scenes with editable prompts](screenshots/plan.png)

To skip that step, switch on **Generate right away**. You can still read each prompt afterwards, under **How it was made**.

In a sequence, characters can still drift between scenes, because most models draw each picture separately.

![The finished sequence, with the result of each check](screenshots/gallery.png)

## Use your own pictures

Press **Add a picture** at the top, or drop or paste one into the window. Genwell adds a copy, at most 2048 pixels on its longest side and without the location stored in many photos. The original file is not touched.

![A picture of your own, ready to be changed](screenshots/own.png)

- **Paint an area to redo** changes only what you paint.
- **Change something** edits the picture if the model can do that. Other models redraw all of it, so details everywhere shift a little.
- **Check** looks for flaws. Your own pictures are only checked when you ask.

If AI Horde or a [paid service](getting-started.md#paid-services) does the work, the picture is sent there.

## See and stop jobs

**Jobs** at the top of the window shows how much is waiting. Click it for the list, which covers pictures, fixes and checks from all four apps:

- **Pending:** what is being made now and what comes after it. Stop one, or press **Stop all**.
- **Completed:** what finished, failed or was stopped since Genwell started, up to the last 200. Open a picture, or try a failed one again.

Chat and roleplay replies and improved prompts are not in the list. They have a button of their own.

![The list of jobs, with pending ones above completed ones](screenshots/jobs.png)

## Find and repeat pictures

Pictures made in the other apps stay there. To see them here too, switch on **From all apps**.

Search looks at titles, ideas, prompts and model names. Press **Favourite** in an open picture to keep it under **Favourites**. **Select** lets you mark or delete several at once, with all their versions.

![Two pictures selected](screenshots/select.png)

### Collections

A collection is a name for pictures that belong together. In an open picture, or with **Select**, choose **Add to a collection**. Then choose the collection above the pictures to see only those, also from the other apps. New versions of a picture stay in its collections. Deleting a collection keeps its pictures.

![A collection above the pictures](screenshots/collections.png)

**Use again**, in an open picture, puts its idea, prompt, shape and seed back in the form. With the same model and settings you get the same picture again, so you can change one thing at a time. Most paid services ignore the seed and draw a new one. To choose a seed yourself, open **More options**.

## Check pictures

With **Check pictures** on, the vision model compares each picture with your request and looks for mistakes. Open a picture to see what it found.

Vision models miss things, small ones especially. "No issues found" means that no mistake was spotted, not that there is none.

![One issue found, with a suggested fix](screenshots/problem.png)

## Fix mistakes

Press **Fix** to use the suggestion. You can edit it first.

| Situation | What Fix does |
|---|---|
| The model can edit pictures (Kontext, Qwen Image Edit, Flux 2, Flux 3 klein, paid services) | Tells it what to change |
| A small flaw in one place | Redraws only that area, enlarged, and blends it in |
| Something missing or wrong overall | Rewrites the prompt and tries again with the same seed |

**Auto-fix**, above the pictures, does this without asking, at most twice per picture.

### Paint an area

If a flaw was missed, press **Paint an area to redo**, paint over it, and describe what should be there. **Change something** takes a request in words, such as "make it night".

![Painting over an area to redo](screenshots/paint.png)

### Extend

**Extend** draws more around a picture. Choose the sides and how much, up to half of the picture on each side, and say what should be there if you like. The picture itself stays as it is, except for a narrow band where old and new meet. Models that draw from words only cannot do this, and a paid service may match the edges less well.

![Extending a picture to the top and the right](screenshots/extend.png)

### Upscale

With an upscaler in koboldcpp, **Upscale 2×** and **4×** enlarge a picture and keep its details. Without one, **Upscale 1.5×** lets the image model redraw it larger, so small details may change. Both make a new version. AI Horde and paid services cannot do this.

### Compare versions

Every fix makes a new version, and earlier ones are always kept. **Before and after** shows the two with a line you can drag.

![Before and after, side by side](screenshots/before-after.png)

## Undo and trash

Deleting asks no questions, because you can take it back: press **Undo** in the message that appears. Whole chats, characters and comics do ask first.

Everything deleted in Genwell goes to the trash for 30 days: pictures, characters, chats, comics and single messages, with whatever belongs to them. The bin at the top of the window opens it when there is something in it. **Restore** puts something back where it was. **Delete for good** and **Empty trash** free the space at once.

![The trash, with one picture in it](screenshots/trash.png)

The trash is the folder `trash` in `genwell-data`. Files you delete yourself in the file manager do not go there.
