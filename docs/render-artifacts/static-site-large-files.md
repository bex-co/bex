# Static-site files over 32 MiB on Render (w6/m737/t001)

How Render's static sites answer requests for files larger than bex's 32 MiB in-memory bound (`maxOriginObjectBytes`), read with `curl` on 2026-12-02 between 05:10 and 05:21 UTC (2026-12-01 local). These are public sites only: workers have no Render account. Render's [static-sites](https://render.com/docs/static-sites) and [redirects-rewrites](https://render.com/docs/redirects-rewrites) pages name no per-file limit (read 2026-12-01).

## How the sites were found

- **Web search:** three queries (`site:onrender.com godot game`, `"onrender.com" unity webgl`, `"onrender.com" pyodide static site`). They gave two hosts, and neither counts. One is an Express web service, not a static site: it sends `x-powered-by: Express`, `cache-control: public, max-age=0` with no `s-maxage`, `cf-cache-status: DYNAMIC` and no HSTS. The other is suspended (`x-render-routing: suspend`).
- **GitHub code search:** `staticPublishPath filename:render.yaml` gave 1,000 hits in 728 repositories. Every blob over 20 MB was listed in the 68 repositories larger than 60 MB, and 13 `render.yaml` files were read. That gave six hosts guessed from the service names (three live, three `x-render-routing: no-server`) and one more from a repository's homepage field.

Each host below is a Render **static site**. Its `render.yaml` declares `env: static` or `runtime: static`, and every response carried Render's static-site headers: `rndr-id`, `cache-control: public, max-age=0, s-maxage=300`, `strict-transport-security: max-age=315360000; includeSubdomains; preload`, `x-content-type-options: nosniff` and a `cf-cache-status` of `MISS`, `HIT` or `EXPIRED`.

## Uncompressed files over 32 MiB

| URL | Type | Bytes | ETag |
| --- | --- | --- | --- |
| `freelance-euradicle.onrender.com/Testimonial/6.mp4` | `video/mp4` | 64,074,101 | `"fae368970ed1265d0ceefa017801f2a5-13"` |
| `manasika-wellness.onrender.com/data/datasets/ai_companion/mental_health_support_chat_augmented.json.gz` | `application/gzip` | 58,927,966 | `"b1c1731a036c1157e01366360685b816-12"` |
| `lbk-studio.onrender.com/casa-beulah-park/tour-ai.mp4` | `video/mp4` | 39,731,704 | `"c04e87fdf8abad456ca02fbac296f434-8"` |

All three answered alike. The values below are from `6.mp4`.

| Request | Status | Headers | Bytes received |
| --- | --- | --- | --- |
| `GET`, `Accept-Encoding: identity` | 200 | `content-length: 64074101`, `accept-ranges: bytes`, the strong ETag, no `content-encoding` | 64,074,101 |
| `HEAD` | 200 | the same, `content-length` and `accept-ranges` included | 0 |
| `Range: bytes=1000000-1000999` | 206 | `content-length: 1000`, `content-range: bytes 1000000-1000999/64074101` | 1,000 |
| `If-None-Match:` the ETag | 304 | the same ETag | 0 |
| `Accept-Encoding: br, gzip` | 200 | no `content-encoding`, the ETag still strong | 64,074,101 |
| `Range:` past the end | 416 | `content-length: 0`, `content-range: bytes */64074101` | 0 |

Those six were edge `HIT`s: a first `HEAD` had already cached each file, and that `HEAD` was a `MISS`. Requests that missed the edge cache on sibling files answered the same way: `Testimonial/5.mp4` (58,917,883 bytes) gave a `Range` 206 with `content-range: bytes 1000000-1000999/58917883`, `Home/background.mp4` (34,568,476 bytes) gave a `GET` 200 with `content-length`, `accept-ranges` and every byte, and `Testimonial/4.mp4` gave 416 with `bytes */24536778` to a `Range` past its end.

### The 416's full headers (w6/213)

Read with `curl` on 2026-12-02 between 11:46 and 11:48 UTC. `6.mp4` answered `Range: bytes=64074110-` twice, first `EXPIRED` and then `HIT`, with the same headers:

```
HTTP/2 416
content-length: 0
cache-control: public, max-age=0, s-maxage=300
content-range: bytes */64074101
etag: "fae368970ed1265d0ceefa017801f2a5-13"
last-modified: Wed, 18 Mar 2026 03:11:40 UTC
rndr-id: …
server: cloudflare
strict-transport-security: max-age=315360000; includeSubdomains; preload
vary: Accept-Encoding
x-content-type-options: nosniff
cf-cache-status: EXPIRED
```

There was no body, no `content-type`, no `accept-ranges` and no `content-encoding`. The 416 carries the file's own `cache-control`, strong `etag` and `last-modified`. Other files answered the same way:

- `Testimonial/4.mp4` (24,536,778 bytes) and `Approach/SK.png` (a small image) sent the same headers with their own `content-range`, tag and time.
- `index.html` (243 br bytes) was asked with `Accept-Encoding: br`. A `Range` inside its br body got a 206 of br bytes, and one past the end got the 416 with `content-range: bytes */243`, the br body's strong tag and no `content-encoding`.
- `lbk-studio`'s `tour-ai.mp4` sent the site's own header rules on the 416 too: `content-security-policy`, `cross-origin-opener-policy`, `permissions-policy`, `referrer-policy` and `x-frame-options: DENY`.

A malformed `Range` is a different case. On `Home/b4logo.png`, `bytes=abc`, `items=0-9` and `bytes=0-9,abc` got 200 and the whole body, while `bytes=9-2` and `bytes=-0` got the empty 416 with `content-range: bytes */6695`. On `6.mp4`, `bytes=abc` got 200 and all 64,074,101 bytes. The next section has the full reading ([w6/215](../../.pm/w6/done/215.md)).

### How the edge reads a `Range` (w6/215)

Read with `curl` on 2026-12-02 between 12:50 and 13:00 UTC, about 200 read-only requests. `freelance-euradicle`'s `Home/b4logo.png` (6,695 bytes) and `Testimonial/6.mp4` (64,074,101 bytes) each got the same 50 forms and answered every one alike, and the PNG got about 50 more. Most were edge `HIT`s. Fourteen of the site's other files got one form each as their first request, each a `MISS`, and answered as the `HIT`s did. The 243-byte br `index.html` and `sveltekit-static`'s `favicon.png` (1,408 bytes) got a subset, with the same answers. Each answer was one of three:

- **200 and the whole body**, with `content-length` and `accept-ranges: bytes`, as with no `Range`. This is how the edge **ignores** a header.
- **The empty 416** with `content-range: bytes */<size>`, as for a range past the end. This is how it **refuses** one.
- **206** of the ranges it **reads**: one range with `content-range`, or several as `multipart/byteranges`, on the 64 MB file too.

The forms, on the 6,695-byte PNG:

| Form | Answer |
| --- | --- |
| `bytes=abc`, `items=0-9`, `bytes`, an empty value, `bytes=Bytes=0-9` | ignored |
| `bytes =0-9`, `bytes = 0-9`, `bytes=0 - 9`, `bytes=0-9 20-29` | ignored |
| `bytes=,`, `bytes=0-9,`, `bytes=,0-9`, `bytes=0-9,,20-29`, `bytes=0-9,20-29,` | ignored |
| `bytes=--1`, `bytes=1-a`, `bytes=a-9`, `bytes=+0-9`, `bytes=0-+9`, `bytes=0x0-9`, `bytes=0-9;x`, `bytes=0-9,abc` | ignored |
| `bytes=0-0,0-0`, `bytes=0-9,0-9`, `bytes=0-9,5-14`, `bytes=0-9,9-19`, `bytes=0-6690,-10`, `bytes=-5,-10` | ignored |
| `bytes=20-29,0-9`, `bytes=-10,0-9`, `bytes=6000-,0-9`, `bytes=0-9,20-29,10-15` | ignored |
| 500 or 600 one-byte specs, or 499 and one past the end | ignored |
| `bytes=`, `bytes= `, `bytes=<tab>`, `bytes=-`, `bytes=-0`, `bytes=9-2` | refused |
| `bytes=99999999-`, `bytes=6695-6695`, `bytes=99999999999999999999-`, `bytes=-99999999999999999999` | refused |
| `bytes=0-9`, ` bytes=0-9`, `bytes= 0-9`, `bytes=0-9 `, a tab either side, `Bytes=0-9`, `BYTES=0-9`, `bytes=00-09` | 206 `bytes 0-9/6695` |
| `bytes=0-`, `bytes=-6695`, `bytes=-6696`, `bytes=-99999999`, `bytes=0-99999999`, `bytes=0-99999999999999999999` | 206 `bytes 0-6694/6695` |
| `bytes=0-9,9-2`, `bytes=0-9,-0`, `bytes=0-9,99999999-`, `bytes=99999999-,0-9` | 206 `bytes 0-9/6695` |
| `bytes=0-9,20-29`, `bytes=0-9, 20-29`, `bytes=0-9 ,20-29`, `bytes=0-9 , 20-29`, `bytes=0-9,9-2,20-29`, `bytes=0-9,-0,20-29` | 206 multipart, two parts |
| `bytes=0-9,10-19`, `bytes=0-9,11-19`, `bytes=0-9,10-`, `bytes=0-9,-10`, a 12,017-byte header of two ranges with 3,000 leading zeros | 206 multipart, two parts |
| 10, 50, 100, 200, 400 or 499 one-byte specs | 206 multipart, one part each |
| Two `Range` lines, `bytes=0-9` then `bytes=20-29`, over HTTP/2 and HTTP/1.1 | 206 `bytes 0-9/6695` |

So the edge reads a `Range` like this:

- **Unit.** The unit is `bytes` in any case, followed at once by `=`.
- **Space.** Space and tab may surround the value, the set after `=` and each spec, but not sit inside a spec.
- **Specs.** Each spec is decimal digits only, in the form `first-last`, `first-` or `-suffix`. An empty spec makes the edge ignore the header, but an empty set is refused.
- **Specs no byte satisfies** are dropped. These are a first byte past the end, a last byte before the first, a zero suffix, a bare `-`, and a first byte or suffix too large for 64 bits. A last byte past the end, even one too large for 64 bits, is read as the last byte. A suffix longer than the body is the whole body. When no spec is left, the header is refused.
- **Order.** The ranges left must ascend without overlapping. Adjacent ranges are allowed and are not merged.
- **Count.** A header may name at most 499 specs. Satisfiable or not, 500 is ignored. The 12,017-byte header shows the limit counts specs, not bytes.

A `HEAD` got the same status and headers as a `GET`. An ignored form's 200 carried the same headers as a plain `GET`, and a refused form's 416 the same as the range past the end above. On the br `index.html`, a 206 and a multipart 206 came in br bytes with `content-encoding: br`, and the 416 named the br length.

## A compressible file over 32 MiB

`mimi-games-hzi0.onrender.com/unity/tag-game/Build/WebBuild.wasm`, `application/wasm`, 59,470,407 bytes. All six requests were edge `HIT`s.

| Request | Status | Headers | Bytes received |
| --- | --- | --- | --- |
| `GET`, identity | 200 | no `content-length`, no `accept-ranges`, no `content-encoding`, weak ETag `W/"07b4ee085058ebc6c88d274a7233d786-12"` | 59,470,407 |
| `HEAD` | 200 | no `content-length`, the weak ETag | 0 |
| `Range: bytes=1000000-1000999` | 200 | the range ignored: no `content-range`, the weak ETag | 59,470,407 |
| `If-None-Match:` the weak ETag | 304 | the **strong** ETag `"07b4…-12"` | 0 |
| `Accept-Encoding: br, gzip` | 200 | `content-encoding: br`, the strong ETag | 14,929,837 |
| `Range:` past the end | 200 | the whole body, not a 416 | 59,470,407 |

`Accept-Encoding: gzip` got `content-encoding: gzip` with a weak ETag (15,317,615 bytes), a `Range` with `br, gzip` got the whole br body with 200, and the strong ETag in `If-None-Match` got 304 in identity and in br. Copies the edge had let expire (`cf-cache-status: EXPIRED`) answered the same way: another game's `.wasm` gave its identity `GET` a weak ETag and no `content-length` (40,785,980 bytes), a third's ignored a `Range` (46,167,565 bytes), and a fourth answered a past-end `Range` with the whole br body (11,256,747 bytes). A 15,058,860-byte JSON file on `manasika-wellness` that missed the edge cache did the same: a `Range` got the whole body with 200, br 3,352,448 bytes, gzip 3,321,187 bytes, and a past-end `Range` 200.

## What it shows

- **No per-file limit.** Every file was served whole, up to 64,074,101 bytes, where bex answered `413 object too large` above 32 MiB.
- **An uncompressed type is one representation.** A large file has a strong ETag, `content-length`, `accept-ranges`, 206 ranges, 304 and a 416 past the end, the same as a small one.
- **A compressible type is compressed whatever its size.** Render's origin compresses a 59 MB `.wasm` and a 15 MB JSON file with br as it does a small one. Their identity bodies follow the small files' rule (w8-routine/361, w8-routine/362): a weak ETag, no ranges, and a strong ETag on the 304. bex sent identity above 8 MiB (`maxBrotliBytes`), filed as [w6/210](../../.pm/w6/done/210.md). Since w6/m744 the site's publish stores br and gzip variants of such a file, served with the same tags and no ranges ([ADR029](../ADR029-static-sites.md) § Brotli bounds).
- **Render's ETag is the object store's.** Files of 5 MiB or less carry a plain MD5. Larger ones carry `<md5>-N` with N = ceil(size / 5,242,880): a 5,755,788-byte file got `-2` and `6.mp4` got `-13`. That is an S3 multipart tag with 5 MiB parts, passed through.

## Incidental observations

None of these are in m737's scope.

- `last-modified` was sent on every response, ending in `UTC` and not `GMT` (w6/208).
- `.data` files are served `binary/octet-stream` (w6/209).
- A query string does not bypass the edge cache: `?cb=<random>` still answered `HIT` with the same `age`.
- Compressible responses carried `vary: Accept-Encoding` twice, the `.mp4` responses once.
- `lbk-studio`'s `render.yaml` sets `Strict-Transport-Security: max-age=63072000; includeSubDomains; preload`, yet its responses carried only Render's `max-age=315360000…`, while its other custom headers (`x-frame-options: DENY`, CSP, COOP) came through. **Verified 2026-12-01 (w6/206):** on its `onrender.com` host Render's HSTS replaces a site's own HSTS rule, and a custom domain carries the rule, as `delsol-clock.onrender.com` and `delsol.markgarrison.io` answer ([ADR029](../ADR029-static-sites.md) § Security headers).
