# A static site's images on Render (w8-routine/m1002, w8-routine/m1005)

Which form of an image a Render static site sends to which request, and with which headers. Read on 2026-12-31 with `GET` and `HEAD` only, all through Cloudflare's `SJC`, in two rounds:

- **16:10 to 17:07 UTC** (w8-routine/m1002), with `curl` 8.5.0: six images of Render's own examples (`gatsby`, `gridsome` and `sveltekit-static` `.onrender.com`), one GIF, and fifteen PNG and JPEG images of public static sites, one of them on a custom domain.
- **22:26 to 22:51 UTC** (w8-routine/m1005): 58 images of 32 public static sites (names left out), 23 of them GIFs, each asked for with a browser's `Accept`, and 25 to 40 seconds later with a browser's and with `*/*`. That took 192 `GET`s, at most 15 to one host, and 194 `HEAD`s, one or two to a host, to find which of 175 hosts named in public repositories are live static sites. The published file was read from the site's repository.

Render's documentation names none of this. The answers carry `cf-polished` and `cf-bgj: imgq:85,h2pri`, the fields of Cloudflare's [Polish](https://developers.cloudflare.com/images/polish/): by them, lossy at quality 85 with WebP on. [Its documentation](https://developers.cloudflare.com/images/polish/compression/) and [its statuses](https://developers.cloudflare.com/images/polish/cf-polished-statuses/) (both read the same day) are cited below where no answer was read.

## The form

| File | An `Accept` that names `image/webp` | Any other | Read on |
| --- | --- | --- | --- |
| a PNG | a lossy WebP, its transparency lossless in an `ALPH` chunk | a smaller PNG, every pixel as drawn; the color of a pixel that does not show may change | 12 files |
| a PNG of 16 bits a channel | a lossy WebP | a PNG of 8 bits a channel, each rounded to the nearest | 4 files; the rounding on three |
| a JPEG (`.jpg`, `.jpeg`) | a lossy WebP | a JPEG at quality 85, at most 64 of 255 off in any pixel | 7 files, one of 7,452,757 bytes and 3872 × 2592 pixels |
| a PNG whose WebP is no smaller | the smaller PNG | the smaller PNG | 3 files |
| a JPEG that quality 85 does not make smaller | the WebP | the published bytes | 1 file, 326,301 bytes |
| an animated GIF | an animated WebP | a smaller GIF, every pixel the published one | 15 files |
| an animated GIF whose WebP is no smaller | the smaller GIF | the same | 4 files, one of them w8-routine/m1002's |
| an animated GIF nothing makes smaller | the published bytes | the same | 5 files, one of 9,927,324 bytes |
| an image of over 20 MiB | the published bytes, `cf-polished: input_too_large` | the same | 1 JPEG, 22,906,933 bytes |
| a WebP, an SVG, an icon | the published bytes | the same | 4 files, in the item's README |

- **How large in pixels** makes no difference up to the largest read, whatever Polish's documentation says of 4,000 pixels: JPEGs of 6782 × 4912, 5712 × 4284 and 4352 × 4096, and transparent PNGs of 5120 × 5120, 6144 × 2048 and 2688 × 3072 came re-encoded. The two of 5120 × 5120 and one of 2938 × 2463 were still the published file after 25 seconds, and re-encoded some minutes later.
- **A WebP is measured against the published file,** not against the image's own smaller format: one GIF's went out at 918,254 bytes beside a GIF of 843,236, and one JPEG's at 582,618 beside a JPEG of 499,406.
- **Never larger than published,** and always of the published size in pixels.
- **When:** the answer to a `MISS` is the published file, and so are some `EXPIRED` ones. The next read, 1 to 20 seconds later, was the smaller form for 11 of 12 images.
- **A custom domain** gets the same (1 file).
- **A header rule's own `Cache-Control`** changes nothing: `public, max-age=0, must-revalidate` and `public, max-age=31536000, immutable`, one file each.

### What becomes of a color profile, an orientation and a copyright

| The published image | WebP | Its own format | Read on |
| --- | --- | --- | --- |
| a JPEG with a camera's orientation (5, 6 and 8) | the pixels turned, no Exif orientation | the same | 4 files |
| a JPEG with a color profile (Adobe RGB, Display P3, ProPhoto) | the colors converted to sRGB, no profile | the same | 9 files |
| a PNG with a color profile | the colors converted to sRGB, no profile | the published pixels and profile; one of sRGB becomes an `sRGB` chunk | 5 files |
| a PNG in Display P3 by a profile and a `cICP` chunk, as a Mac's screenshot has them | as the row above | the published pixels and the profile, without `cICP` | 2 files |
| a PNG with a gamma of 0.45 (`gAMA` 45000) | the published levels, no gamma | the published pixels and `gAMA` | 1 file |
| a JPEG whose Exif names a copyright | an `EXIF` chunk with that field alone | Exif with that field alone | 4 files, and 11 with other Exif and none of it kept |

### A GIF

- **The smaller GIF** has every frame cut to what changes, the pixels in it that do not change transparent where that is shorter, and one color table for all frames where they fit in 256 colors. A frame that shows what the last one did is dropped and its time added to the last one's (6 of 23 files).
- **The WebP** has a frame for each published one, cut the same way, at even places. It draws every pixel of its rectangle. Each is lossy or lossless: a drawing's are all lossless but for the first, a photo's all lossy, and some files have both. A transparent GIF stays transparent.
- **Time and repeats** are the published ones, but for one WebP whose 130 ms were 129.
- **`cf-polished`** is `webp_bigger` in four of the eight files that got no WebP, and `ok, orig_size=<published bytes>` with `Vary: Accept-Encoding` in the other four, whose GIF was the published one too.

| GIFs | Published | Render, `*/*` | Render, a browser | bex, `*/*` | bex, a browser |
| --- | --- | --- | --- | --- | --- |
| 6 drawings, 48 × 48 to 1120 × 90, 23 to 193 frames | 857,789 | 311,268 | 274,037 | 314,001 | 155,730 |
| 11 transparent icons and drawings, 100 × 100 to 1200 × 1200, 41 to 150 frames | 2,891,660 | 2,294,681 | 954,453 | 2,393,260 | 861,832 |
| 3 recordings of a screen, 630 × 400 and 1920 × 1080, 8 to 91 frames | 1,155,758 | 1,147,123 | 935,411 | 1,141,305 | 637,254 |
| 3 clips like photos, 480 × 910 to 1000 × 491, 20 to 73 frames | 12,062,506 | 11,299,482 | 11,374,500 | 11,143,524 | 5,027,640 |

### `Accept`

Read on `https://gatsby.onrender.com/icons/icon-48x48.png`, 2,813 bytes published, 1,436 as WebP and 2,612 as PNG, one request each:

| `Accept` | Sent |
| --- | --- |
| `image/avif,image/webp,*/*;q=0.8`, `image/webp`, `IMAGE/WEBP`, `image/png, image/webp`, `image/webp;q=0.1,image/png`, `image/webp;foo=bar`, and two lines, `image/png` and `image/webp` | WebP |
| none, an empty one, `*/*`, `image/*`, `image/png`, `image/avif`, `text/html`, `image/webp;q=0`, `image/webp;q=0.0, image/png`, `image/web`, `xximage/webpx` | PNG |

So the type is looked for by name, in any case and at any weight but zero, and a wildcard does not name it.

## The headers

The published file's strong `ETag`, `Last-Modified` and `Cache-Control` come with every form.

| Request | Answer |
| --- | --- |
| `GET` and `HEAD` | `200`, the form's `Content-Type` and `Content-Length`, `Accept-Ranges: bytes` |
| `Range: bytes=0-99` | `206`, `Content-Range: bytes 0-99/1436` for the WebP and `0-99/2612` for the PNG |
| two ranges | `206`, `multipart/byteranges` of the form |
| a range past the form's end | `416`, `Content-Range: bytes */1436` |
| the same range with `If-Range` and the published tag | `206` of the form this request is sent. The tag is one for every form, so a download begun in one form and resumed in another would join two files |
| `If-Range` with another tag | `200` |
| `If-None-Match` with the published tag | `304` with the `200`'s `ETag`, `Last-Modified`, `Vary` and `cf-polished`, whichever form the visitor holds |

- **`Vary`** is one line: `accept, accept-encoding` where there is a WebP, for every request, and `Accept-Encoding` where there is none.
- **`cf-polished`** is `ok, orig_size=<published bytes>` where there is a WebP, also when the image's own format is the published file, and `webp_bigger` where there is none.
- **`cf-bgj`** (`imgq:85,h2pri`, in either order) and **`priority`** (`u=4;i=?0,cf-chb=(45;u=5;i=?0)`) say how Cloudflare re-encoded the image and how it orders the bytes over HTTP/2.
- **Order.** The file's own fields keep the places of [§ A static site's answers](edge-headers.md#a-static-sites-answers-w8-routine537). `cf-polished` stands by name among them in 14 of 22 answers and after them in the rest; `priority` and `cf-bgj` follow `Accept-Ranges`, on either side of `cf-cache-status`. In a `304` the file's own fields keep their places by name, with `Age` after them (9 of 9, four images), where any other image's `304` has its last two fields after `Cache-Control`.

## Not read

Looked for among the images of 2,790 public repositories with a Render static site or an address at `onrender.com`, some 8,900 of them read as far as their header ([w8-routine/615](../../.pm/w8-routine/blocked/615.md) has what would answer them):

- **An animated PNG:** none.
- **A CMYK JPEG:** one file, in five repositories, none of them live.
- **A PNG with a gamma or primaries far from sRGB's,** or with an orientation: none.
- **A still GIF, one that plays once or a set number of times, and one with frames of under 20 ms:** some, on no live static site.
- **An animated WebP,** a PNG and a GIF of over 20 MiB: on no live static site.

Not looked for: a header rule with `no-transform`, a `Vary` or a `Content-Type` of its own on an image. Polish's documentation says it leaves an image whose origin sends a `Vary` other than `Accept-Encoding`. None of 798 public `render.yaml`s with a static site has a `no-transform`. Nor a web service with edge caching on.

## What bex answers

[ADR029 § Images](../ADR029-static-sites.md#images-w8-routinem1002) has the design. bex's static server sends the forms by these rules, with `ETag`, `Last-Modified`, `Cache-Control`, `Vary` and `cf-polished` as above, and by name in the `304`. `TestAnImageGoesOutInTheFormTheRequestTakes`, `TestAnImageWithoutAFormGoesOutAsPublished`, `TestAnImagesRangesAndConditionsGoByItsForm`, `TestAHeaderRuleKeepsAnImageAsPublished` and `TestAReencodedImagesFieldOrder` pin them. Read on production on 2026-12-31 (pin `1c55e0776e65`): 23 generated files by these rules on the platform host, on a custom domain, after a republish and after a rollback, with no difference ([w8-routine/m1002](../../.pm/w8-routine/done/m1002/README.md)). Read again on 2027-01-01 (pin `6a7307d2dd9f`) with 16 GIFs, seven PNGs and seven JPEGs, the kinds w8-routine/m1005 added among them: no difference, and each GIF's forms play the published pictures for as long and as often, by Pillow and by Chrome 152 ([w8-routine/m1005](../../.pm/w8-routine/done/m1005/done/t006.md)). It differs in these places ([ADR018 § Services & lifecycle](../ADR018/services-lifecycle.md)):

- **The first answer:** the published file for as long as the Job of the next point runs, and the smaller form from then on, to an image's first visitor too, where Render's first answer for an image is always the published file ([w8-routine/614](../../.pm/w8-routine/blocked/614.md)). Until w8-routine/611 (2027-01-01) the publish had made the forms of the largest images before the site was live.
- **All of a site's images together:** no deploy waits for them, as on Render. A Job makes every image's forms once the deploy is live ([ADR029 § Images left](../ADR029-static-sites.md#images-left-w8-routinem1003)), whether or not anyone has asked for them, where Render makes an image's within about a minute of its first request. On production on 2027-01-01 (pin `6a7307d2dd9f`) a small site's were there 6 to 7 s after the deploy was live, and those of 200 photos of 1.1 MB about a minute after it. One that Job cannot make stays as published until the next deploy. Those its time does not reach get another Job, up to twelve a deploy ([w8-routine/620](../../.pm/w8-routine/done/620.md)).
- **A WebP goes out only where it is the smallest form,** so a browser never loads more than the image's own format would take.
- **A color profile stays with a JPEG and with every WebP.** The picture looks the same, and on a screen with more colors than sRGB it keeps them.
- **A GIF's WebP drops the frames that change nothing too,** as its GIF does.
- **A few large images get less** ([w8-routine/619](../../.pm/w8-routine/blocked/619.md)): a photo of 24 to 48 million pixels that weighs over about 15 MB, and an image of over 84 million pixels, or 74 if it is transparent, get no WebP. Their own format still goes out smaller where there is the memory to decode them.
- **No `cf-bgj` and no `priority`:** they describe Cloudflare's own ordering of an image's bytes, which bex's edge does not do ([w8-routine/614](../../.pm/w8-routine/blocked/614.md)).
