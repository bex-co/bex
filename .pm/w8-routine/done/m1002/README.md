# w8-routine · m1002 — A static site's PNG and JPEG images go out recompressed, and as WebP to a browser that takes it, as on Render

**Worker:** worker8 **Goal:** a site's images weigh on bex what they weigh on Render, with nothing for the customer to set. **Status:** done 2026-12-31 (walked on production pin `1c55e0776e65`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Render's rules for a static site's images are read and recorded — **DONE** | 45m | — |
| [t002](done/t002.md) | An encoder is chosen and measured on real images — **DONE** | 45m | — |
| [t003](done/t003.md) | A publish stores each image's smaller forms beside the site — **DONE** | 1h | t001, t002 |
| [t004](done/t004.md) | The static server answers with the form the request takes — **DONE** | 1h | t001, t003 |
| [t005](done/t005.md) | ADR029 and the ledger carry the rules and what is left — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Production is walked beside Render — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

## Definition of done

On production, for a static site made with the bex CLI that publishes a PNG, a JPEG, a WebP, an SVG and an icon:

- With `Accept: image/avif,image/webp,*/*;q=0.8`, the PNG and the JPEG come as `image/webp`, smaller than published, when WebP is the smaller form.
- With `Accept: image/png` or `*/*`, they come in their own format and no larger than published. The PNG's pixels are the published ones as drawn.
- The WebP, the SVG and the icon are the published bytes.
- `ETag`, `Last-Modified` and `Cache-Control` are the published file's in every form. `HEAD`, a `Range`, `If-None-Match` and `Vary` answer as t001 records.
- A site with an image no decoder reads still publishes, and that image is served as published.

## What differs

Read on 2026-12-31, 14:44–15:20 UTC. The bex copies were built from the same commits on pin `8f3f6ddb2044` in `bex-canary` by the released bex v0.12.0. The published file is the same on both.

| Image | bex, any request | Render, a browser's `Accept` | Render, `image/png` or `*/*` |
| --- | --- | --- | --- |
| Render's own example: `https://gatsby.onrender.com/icons/icon-512x512.png` | not built | WebP 10,466 | PNG 22,401 of 22,446 |
| a logo, PNG, 1024 × 1024 with transparency | 674,486 | WebP 84,314 | PNG 452,214 |
| an app icon, PNG | 1,031,498 | WebP 74,502 | not read again |
| a screenshot, PNG, 1080 × 2400 | 220,340 | WebP 98,552 | PNG 149,010 |
| a photo, JPEG, 810 × 1080 | 885,569 | WebP 111,864 | JPEG 137,773 |
| a photo, JPEG, 810 × 1080 | 79,690 | WebP 54,578 | JPEG 76,422 |
| a share image, JPEG, 1200 × 630 | 74,743 | WebP 32,936 | JPEG 48,758 |
| an illustration, PNG, 1651 × 890 | 647,726 | WebP 86,120 | PNG 512,573 |
| a picture, PNG | 119,438 | WebP 23,890 | not read again |

The eight images of public sites weigh 3,733,490 bytes on bex and 566,756 on Render. Render's answers carry `cf-polished: ok, orig_size=<published size>` and `cf-bgj: imgq:85,h2pri`: Cloudflare's [Polish](https://developers.cloudflare.com/images/polish/), by its headers lossy at quality 85, with WebP on. No page of Render's documentation names it (`llms-full.txt`, read the same day).

**Render's rules, as far as read:**

- **When:** the first answer after a fetch (`MISS`, sometimes `EXPIRED`) is the published file. The smaller forms follow within about a minute, often within a second.
- **WebP** goes to an `Accept` that names `image/webp`. `image/*` and `*/*` get the image's own format. None of these images came as AVIF, though the browser's `Accept` names it.
- **PNG** keeps every pixel as drawn (three files compared). **JPEG** is encoded again: at most 64 of 255 off in any pixel and 0.5 to 0.9 on average (three files). Both keep their size in pixels.
- **When WebP is larger**, `cf-polished: webp_bigger` and the smaller PNG goes to both: `https://gatsby.onrender.com/static/6d91c86c0fde632ba4cd01062fd9ccfa/0552a/gatsby-astronaut.png`, 1,465 of 1,513 bytes.
- **Headers:** the published file's strong `ETag` and `Last-Modified` on every form, and `Accept-Ranges: bytes`. `Vary` is `accept, accept-encoding` when there is a WebP form, `Accept-Encoding` when there is none.
- **Other requests:** a `HEAD` answers as the `GET`. A `Range` counts the bytes of the form sent (`206`, `0-99/54578`). `If-None-Match` with the published tag gets a `304`.
- **As published:** two `.webp` files (9,742 bytes, read again after 44 seconds, and 76,488). SVG files and an icon too, each read once.

## Where it goes on bex

- The publish Job already encodes beside the upload: the `variants` step (`lego/operator/cmd/static-variants`), a container of its own with no store credential, bounded in time and bytes, stores Brotli and gzip forms of large files under the revision's `.encoded/` prefix ([ADR029](../../../../docs/ADR029-static-sites.md) § Publish-time variants above 8 MiB). Images fit the same shape.
- `staticserver.Precompressed` picks the files, `VariantPath` names them, and `storedVariant` reads them through the server's cache, fetch gate and singleflight. Today the choice is by `Accept-Encoding` alone.
- Go's standard library and `golang.org/x/image` read WebP and write none, so t002 picks an encoder.

## Shipped (2026-12-31)

`5f4c021231`: t001 to t005, t008 and t009. What was unverified below is read, or listed as unread, in [static-site-images.md](../../../../docs/render-artifacts/static-site-images.md).

## Unblocked and walked (2026-12-31)

The gate cleared by itself: production runs pin `1c55e0776e65`, which carries `5f4c021231`. Every line of the definition of done holds there ([t006](done/t006.md)), on every way to publish and to reach a site ([t007](done/t007.md)).

- **On production the images add their whole time to a deploy:** 4.1 s for 19 images of 4.3 MB, where the note this milestone shipped with expected under two. It stays within the five seconds, and ADR029 § Images has the figures. [w8-routine/611](../../611.md) asks whether a deploy should wait for images at all.
- **Seen on the way:** two of this walk's builds failed because Docker Hub refused the platform's own base images: [w8-routine/610](../../610.md).

## Unverified

What is left here belongs to [w8-routine/609](../../609.md), but for `no-transform`, the web service with edge caching and Render's billing, which nobody has read.


- GIF, animated images, very large ones, CMYK or 16-bit ones, and what a header rule's `Cache-Control: no-transform` does.
- A custom domain on Render, and a web service with edge caching on. A web service without it is not touched: `httpbin.onrender.com/image/png` is passed on as the app wrote it ([edge-headers.md](../../../../docs/render-artifacts/edge-headers.md)).
- Whether Render bills a site's bandwidth by the smaller form. bex meters the bytes it sends, so a customer's metered bandwidth falls with this.

## Source + Goal linkage

- **Source:** routine `cli-qa`, sweep `7f3c`, 2026-12-31: it built public repositories that Render serves, by the bex CLI from the same commit, and compared the answers. Pages, scripts and stylesheets were the same byte for byte wherever the build's variables were. The images were not.
- **Severity:** minor. Every image shows; it weighs 1.5 to 14 times what it weighs on Render.
- **Already known:** [edge-headers.md](../../../../docs/render-artifacts/edge-headers.md) and ADR029 record that bex sends no Polish headers. No record says the images themselves are smaller.
- **Not the CDN decision:** [w4/742](../../../w4/blocked/742.md) asks the user about a CDN in front of static sites. This needs none. If the user puts Cloudflare there, its Polish could take this over.
- **Goal linkage:** ADR008 § Render parity first.
- **Expected outcome:** a page with photos loads on bex with about the bytes it takes on Render.
- **Why now:** a site moved from Render gets heavier without a word, and its owner pays for the bytes.
- **Dedupe:** `scripts/pm-search.py --all` finds nothing for image optimization, WebP or Polish.
- **Render parity is included:** a tenant's site is what visitors see.
