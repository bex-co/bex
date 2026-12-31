# A static site's images on Render (w8-routine/m1002)

Which form of an image a Render static site sends to which request, and with which headers. Read with `curl` 8.5.0 on 2026-12-31 between 16:10 and 17:07 UTC, `GET` and `HEAD` only, all through Cloudflare's `SJC`. The images are six of Render's own examples (`gatsby`, `gridsome` and `sveltekit-static` `.onrender.com`), one GIF, and fifteen PNG and JPEG images of public static sites found through public `render.yaml`s and by `w8-routine/m1002`'s filing sweep (names left out), one of them on a custom domain.

Render's documentation names none of this. The answers carry `cf-polished` and `cf-bgj: imgq:85,h2pri`, the fields of Cloudflare's [Polish](https://developers.cloudflare.com/images/polish/): by them, lossy at quality 85 with WebP on. [Its documentation](https://developers.cloudflare.com/images/polish/compression/) and [its statuses](https://developers.cloudflare.com/images/polish/cf-polished-statuses/) (both read the same day) are cited below where no answer was read.

## The form

| File | An `Accept` that names `image/webp` | Any other | Read on |
| --- | --- | --- | --- |
| a PNG | a lossy WebP, its transparency lossless in an `ALPH` chunk | a smaller PNG, every pixel as drawn; the color of a pixel that does not show may change | 12 files |
| a JPEG (`.jpg`, `.jpeg`) | a lossy WebP | a JPEG at quality 85, at most 64 of 255 off in any pixel | 7 files, one of 7,452,757 bytes and 3872 × 2592 pixels |
| a PNG whose WebP is no smaller | the smaller PNG | the smaller PNG | 3 files |
| a JPEG that quality 85 does not make smaller | the WebP | the published bytes | 1 file, 326,301 bytes |
| an animated GIF | a smaller GIF, 1,319,581 of 1,499,175 bytes | the same | 1 file |
| a WebP, an SVG, an icon | the published bytes | the same | 4 files, in the item's README |

- **Never larger than published,** and always of the published size in pixels.
- **When:** the answer to a `MISS` is the published file, and so are some `EXPIRED` ones. The next read, 1 to 20 seconds later, was the smaller form for 11 of 12 images.
- **A custom domain** gets the same (1 file).
- **A header rule's own `Cache-Control`** changes nothing: `public, max-age=0, must-revalidate` and `public, max-age=31536000, immutable`, one file each.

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

- An animated PNG or WebP, a PNG of 16 bits a channel, a CMYK JPEG, and an image with a color profile or a camera's orientation.
- An image over 3,872 pixels on a side or 7.5 MB. Polish's documentation asks for less than 4,000 pixels in any dimension and 20 MB (`input_too_large`).
- A header rule with `no-transform`, a `Vary` or a `Content-Type` of its own on an image. Polish's documentation says it leaves an image whose origin sends a `Vary` other than `Accept-Encoding`. None of 798 public `render.yaml`s with a static site has a `no-transform`.
- A web service with edge caching on.

## What bex answers

[ADR029 § Images](../ADR029-static-sites.md#images-w8-routinem1002) has the design. bex's static server sends the forms by these rules, with `ETag`, `Last-Modified`, `Cache-Control`, `Vary` and `cf-polished` as above, and by name in the `304`. `TestAnImageGoesOutInTheFormTheRequestTakes`, `TestAnImageWithoutAFormGoesOutAsPublished`, `TestAnImagesRangesAndConditionsGoByItsForm`, `TestAHeaderRuleKeepsAnImageAsPublished` and `TestAReencodedImagesFieldOrder` pin them. Read on production on 2026-12-31 (pin `1c55e0776e65`): 23 generated files by these rules on the platform host, on a custom domain, after a republish and after a rollback, with no difference ([w8-routine/m1002](../../.pm/w8-routine/done/m1002/README.md)). It differs in four places ([ADR018 § Services & lifecycle](../ADR018/services-lifecycle.md)):

- **From the first answer:** a publish has made the forms of the largest images before the site is live, where Render's first answer is the published file ([w8-routine/614](../../.pm/w8-routine/blocked/614.md)).
- **The rest a few minutes later:** a publish spends at most five seconds on images. A Job makes the forms of those it did not reach once the deploy is live ([ADR029 § Images left](../ADR029-static-sites.md#images-left-w8-routinem1003)), whether or not anyone has asked for them, where Render makes an image's within about a minute of its first request. One that Job cannot make stays as published until the next deploy.
- **A GIF goes out as published** ([w8-routine/m1005](../../.pm/w8-routine/m1005/README.md)).
- **No `cf-bgj` and no `priority`:** they describe Cloudflare's own ordering of an image's bytes, which bex's edge does not do ([w8-routine/614](../../.pm/w8-routine/blocked/614.md)).
