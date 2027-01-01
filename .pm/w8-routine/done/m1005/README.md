# w8-routine · m1005 — A static site's GIFs go out smaller, and the images nobody has read on Render go out as Render sends them

**Worker:** worker8 **Goal:** every kind of image a static site publishes weighs on bex what it weighs on Render, or the ledger says why not. **Status:** done 2027-01-01 (walked on production pin `6a7307d2dd9f`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | What Render sends for each kind of image nobody has read is read and recorded — **DONE** | 1h15m | — |
| [t002](done/t002.md) | ADR029 says how a GIF gets smaller and what bounds it, by measurement — **DONE** | 1h | t001 |
| [t003](done/t003.md) | A GIF gets a smaller GIF and a WebP, each frame checked, within bounds that count every frame — **DONE** | 2h | t002 |
| [t004](done/t004.md) | The other kinds Render re-encodes get their smaller forms — **DONE** | 1h30m | t001 |
| [t005](done/t005.md) | A publish, the pass after it and the static server take a GIF — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Render parity, with a production walk — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 8h30m**.

## Definition of done

1. [static-site-images.md](../../../../docs/render-artifacts/static-site-images.md) says what Render sends for each kind in t001's list, with the time and the count, or that no public site with one was found.
2. On production, in `bex-canary`, an animated GIF comes by those rules: to a browser's `Accept` as an animated WebP where that is the smaller form, and to `*/*` as a GIF no larger than published. Each plays the published frames, for as long and as often. `ETag`, `Last-Modified`, `Cache-Control`, `Vary`, `HEAD`, a `Range` and `If-None-Match` answer as for a PNG.
3. Every other kind Render re-encodes comes re-encoded, or ADR018's Static site row names it with a live owner.
4. An image that is broken, or past a bound with all its frames counted, publishes and is served as published. The site's other images still get their forms, and no deploy waits longer for its images than today's five seconds.
5. The process that decodes stays inside the limits it has today: 432 MiB of images in hand, 960 MiB mapped, 1 GiB for the container.

## Findings from triage (2026-12-31, `c77fc38fcb`)

- **The premise holds.** `reencodedType` (`lego/operator/internal/staticserver/variants.go`) takes `image/png` and `image/jpeg` alone. Of the kinds in the note's point 2, `readHeader` (`lego/operator/internal/staticimage/header.go`) refuses the animated, the 16-bit and the CMYK ones and a PNG's own gamma, and the memory and file-size bounds refuse the large ones.
- **The two libraries the note names are not enough.** Four GIFs, generated and written by Pillow 10.2.0, on one core of an ARM64 workstation, one run each:

  | Generated GIF | Published | Go's `gif.EncodeAll` | `vpx` `EncodeAll`, quality 80 | the same, lossless |
  | --- | --- | --- | --- | --- |
  | a clip, 480 × 320, 30 frames, grain | 3,717,611 | 3,717,646 | 1,433,266 in 0.62 s | 2,719,152 in 0.92 s |
  | a screen recording, 640 × 400, 40 frames, a small part moves | 50,479 | 50,483 | 519,232 in 0.53 s | 71,100 in 1.55 s |
  | a sticker, 256 × 256, 24 frames, transparent | 20,568 | 18,079 | 71,736 in 0.08 s | 12,154 in 0.02 s |
  | a still, 480 × 320 | 207,811 | 207,818 | 86,880 in 0.03 s | 149,676 in 0.02 s |

  - Go writes the frames back as it read them, and three of the four came out a few bytes larger. Only the sticker got smaller, by 12%, which is also what Render's edge took off the one GIF read.
  - `vpx` stores each frame of an animation whole, at the size of the canvas, which suits the clip and makes the recording ten times larger. A WebP may hold frames cut to what changed, but bex has to write that container itself.

- **No second decoder reads an animated WebP whole.** `faithful` reads each WebP back with `golang.org/x/image/webp`, which knows no animation. Each frame has to be taken out and read as a still.
- **A small file can ask for a lot.** `gif.DecodeAll` keeps every frame, and a compressed byte may stand for thousands of pixels. A frame of one pixel on a canvas of 16,383 × 16,383 is one pixel to decode and 268 million to draw, so a bound on the frames' own rectangles alone is not one.
- **One GIF can take the pass's time from the rest.** The pass takes the largest files first, two at a time, and what is in hand when it is stopped is lost. The clip and the recording went in at 7 and 19 million pixels a second, and production took 1.8 times as long as this workstation ([w8-routine/m1002/t006](../../done/m1002/done/t006.md)).
- **What Cloudflare documents** ([configure Polish](https://developers.cloudflare.com/images/polish/configure-polish/), [troubleshooting](https://developers.cloudflare.com/images/polish/troubleshooting-polish/), read 2026-12-31): it compresses "JPEG, PNG, and eligible GIF images", converts a GIF to WebP and never to AVIF, leaves a published WebP alone, and asks for an image under 20 MB and under 4,000 pixels in any dimension. A phone's photo of 4,032 × 3,024 is past that, and bex re-encodes one today. It also says that "sometimes animations with little motion are more efficient as GIF than animated WebP" ([when WebP is skipped](https://developers.cloudflare.com/images/polish/no-webp/)).

## Unblocked and walked (2027-01-01)

The gate cleared by itself: production runs pin `6a7307d2dd9f`, which carries `a740d78b3d` (`git merge-base --is-ancestor`). The definition of done holds there ([t006](done/t006.md)), read on one Free site of 30 generated images, with one build.

- **Every GIF plays as published,** by Pillow and by Chrome's own decoder, and every kind of [t004](done/t004.md) came re-encoded.
- **Left to owners:** the kinds nobody has read on Render ([w8-routine/615](../../blocked/615.md)), the color profile ([w8-routine/617](../../blocked/617.md)) and the most detailed large photos ([w8-routine/619](../../blocked/619.md)).

## Source + Goal linkage

- **Source:** points 1 to 3 of [w8-routine/609](../../done/609.md), promoted on 2026-12-31 by `/loopx w8-routine`. The note came from [w8-routine/m1002](../../done/m1002/README.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). ADR018's Static site row lists the difference as unsigned, and this milestone owns it.
- **Expected outcome:** a page with an animated GIF or a camera's photos loads on bex with about the bytes it takes on Render.
- **Why now:** the publish step, the pass after a deploy and the serving rules are on `main` for PNG and JPEG, so a new kind needs only its own reader, writer and bounds.
- **Severity:** minor. Every image shows.
- **Render parity is included:** a tenant's site is what visitors see. REST, GraphQL, MCP, the CLI and the dashboard do not change.
- **Not in this milestone:** points 4 and 5 of the note, which are the user's to sign off ([w8-routine/614](../../blocked/614.md)) and hold nothing here, and how long a deploy may wait for images ([w8-routine/611](../../611.md)).
