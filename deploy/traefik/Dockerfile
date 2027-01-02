# Traefik, built from the release UPSTREAM names with bex's reviewed patches
# to Go's net/http and to Traefik's proxy (w8-routine/m993,
# docs/ADR022-tenant-isolation.md § The tenant edge's own Traefik build).
#
# Traefik serves every entrypoint with Go's own HTTP server, and three of that
# server's answers come before Traefik's handlers, where no middleware can
# give Render's (docs/render-artifacts/edge-headers.md § A request target Go
# cannot parse, and "*"):
#
# patches/0001-net-http-answer-an-http1-request-target-that-does-not-parse.patch
# answers an HTTP/1 request target url.ParseRequestURI refuses as Render's
# hosts do, in place of Go's plain-text 400: Cloudflare's 400 page, or, for an
# escape the target's end cuts short (/100%), the 520 Cloudflare answers over
# HTTPS and the plain-text 400 it passes on over plain HTTP.
#
# patches/0002-net-http-answer-an-http2-path-that-does-not-parse.patch gives
# the same answers to an HTTP/2 :path, where Go reset the stream with
# PROTOCOL_ERROR.
#
# patches/0003-net-http-answer-an-asterisk-request-target.patch answers every
# "*" target, OPTIONS * among them, with the 400 page, where Go answered
# OPTIONS * with an empty 200.
#
# patches/0004-net-http-answer-a-cut-short-escape-after-cloudflare-s-other-refusals.patch
# answers a cut-short escape only after the refusals Render's Cloudflare
# makes before it passes a request on, each as Cloudflare answers it: a
# method it cannot read, a NUL, a climb above the root, TRACE, PURGE, a
# CDN-Loop past 16 and more than 256 header fields (w8-routine/501).
#
# None of these requests reaches Traefik's handlers, on any entrypoint.
#
# patches/0005-net-http-write-cloudflare-s-reason-phrase-in-an-http1-status-line.patch
# writes Cloudflare's reason phrase, as Render's hosts write it, in every
# HTTP/1.x status line, a backend's code Traefik passes on included, where Go
# wrote StatusText's: "520 <none>", not "520 status code 520"
# (w8-routine/502).
#
# patches/0006-net-http-answer-http-1-1-and-name-the-connection-in-every-http1-answer.patch
# answers every HTTP/1.x request "HTTP/1.1", an HTTP/1.0 one included, and
# names the connection in every answer, "Connection: keep-alive" on one it
# keeps and "Connection: close" on one it closes, as Render's hosts do; an
# HTTP/1.0 connection always closes (w8-routine/508).
#
# patches/0007-net-http-answer-plain-http-sent-to-an-https-port.patch answers
# plain HTTP that reaches a listener on one of Cloudflare's HTTPS ports (443,
# and 8443 in production) as Render's hosts do, in place of Traefik's 404:
# Cloudflare's 253-byte "The plain HTTP request was sent to HTTPS port" page,
# after the 400 and 405 pages of what Cloudflare's front refuses first, with
# the connection closed (w8-routine/512). websecure's TLS connections and the
# other entrypoints are served as before.
#
# patches/0008-net-http-httputil-pass-no-interim-answer-on-and-answer-a-malformed-one.patch
# has Traefik's proxy pass no interim (1xx) answer on, as Render's
# Cloudflare passes none, so the client reads an app's final answer alone,
# and answers an interim that carries a field HTTP/2 forbids, such as
# gunicorn's Connection on an app's final 1xx, with Cloudflare's 520 and
# its header alone, as Render's hosts do (w8-routine/513).
#
# patches/0009-net-http-answer-a-request-the-server-cannot-read-as-render-s-edge-does.patch
# reads a request as Render's Cloudflare front, nginx, reads it, in place of
# Go's plain-text answers: Cloudflare's 400, 501 and 505 pages for a request
# line, Host, Content-Length or transfer coding it cannot read, a page alone
# for HTTP/0.9, and Cloudflare's empty 400 for a control byte in a value. It
# passes on what Cloudflare passes, empty lines ahead of a request, the first
# of several Host fields and a field line it leaves out left out, and ends
# the connection after the front's own answers as nginx does, never waiting
# on a body they leave unread (w8-routine/516).
#
# patches/0010-net-http-read-a-request-line-a-body-s-framing-and-a-request-with-no-host-as-render-s-edge-does.patch
# reads what nginx reads and Go's parser refused as Render's hosts read it:
# a request line with runs of spaces, a space in its target, sent on as
# %20, or a version such as HTTP/1.10; a body framed by its first
# Transfer-Encoding field, "identity" as none and an HTTP/1.0 request's
# "chunked" too; a transfer coding beside a Content-Length, which gets the
# front's 400 page with a ray of its own and never reaches a handler; and
# an HTTP/1.0 request with no Host, which gets Cloudflare's 403
# (w8-routine/m997).
#
# patches/0011-net-http-end-a-connection-the-edge-lingered-on-as-render-s-edge-does.patch
# ends a connection the edge lingered on for a body that did not come as
# nginx does, with a reset over plain TCP and with no TLS close over TLS,
# reaching the socket through each wrapper's NetConn (w8-routine/m997).
#
# patches/0012-net-http-read-the-fields-that-frame-a-request-whole-or-refuse-it.patch
# reads Content-Length, Transfer-Encoding, Host and Connection, which say
# where a request ends and where it goes, whole or refuses the request and
# closes the connection: none of them is among the field lines patch 0009
# leaves out, and a request with more than one Host gets the 400 page.
#
# patches/0013-net-http-keep-an-http-1-0-connection-that-asks-for-keep-alive-after-the-edge-s-own-answers-as-render-s-edge-does.patch
# keeps an HTTP/1.0 connection whose request asks for keep-alive after an
# answer of Cloudflare's own, as Render's edge keeps it: port 80's redirect,
# PURGE's 400, error 1000, too many header fields, a control byte's empty
# 400, the 520 and the 403 to a request with no Host, which over TLS waits
# for a chunked body too. A Handler marks such an answer with "Connection:
# keep-alive", which Traefik's proxy never passes on from an app; the edge
# plugin marks every answer it passes on to an HTTP/1.0 request, and one
# with no length closes the connection, as the front's pages do
# (w8-routine/524, w8-routine/532).
#
# patches/0014-net-http-keep-the-connection-after-a-transfer-coding-only-for-one-chunked-field.patch
# keeps the connection of a request with a transfer coding only when it has
# one Transfer-Encoding field, "chunked". Any other the edge serves, with
# "identity" first or more than one field, gets the answer patch 0010 gives
# it with "Connection: close", and is the last its connection serves.
#
# patches/0015-net-http-end-a-request-whose-body-stops-coming-as-render-s-edge-does.patch
# adds Server.ReadGapTimeout: each read of a request's body waits that long
# for its next bytes, and when one runs out the request ends with no answer,
# an HTTP/1 connection closed (with no TLS close since patch 0026) and an
# HTTP/2 stream reset with PROTOCOL_ERROR, as Render's edge ends a request
# whose client sends nothing for 15 seconds; a body that keeps coming is not
# cut, and the wait for the answer, the keep-alive wait and a hijacked
# connection keep no gap. With it set, a request ReadTimeout cuts gets no
# answer either (w37/m1148).
#
# patches/0016-net-http-write-an-answer-s-header-in-the-order-render-s-edge-writes-it.patch
# writes every HTTP/1.x answer's header in the order Render's hosts write
# it, in place of Go's sorted order: Date, Content-Type, the length or
# Transfer-Encoding and Connection first, then the app's fields by name in
# lower case, Server among them, and cf-cache-status and CF-RAY last, or
# cf-cache-status among them where Cloudflare decodes Render's proxy's
# Brotli. An answer of Cloudflare's own lists its order under the key "Edge
# Order", which no client or app can send and no writer sends on
# (w8-routine/526).
#
# patches/0017-net-http-write-an-answer-s-vary-as-render-s-edge-writes-it.patch
# spells every vary field line of an answer written in that order in lower
# case, as Render's hosts write it, writes the vary Cloudflare adds of its
# own to an answer the app encoded after the app's fields, and reads such
# an answer, which traefik-patches/0005 marks, as passed on as it came while
# it carries the app's Content-Encoding and as decoded once bex's proxy has
# decoded it (w8-routine/528).
#
# patches/0018-net-http-keep-an-http-1-0-connection-that-asks-for-keep-alive-after-the-520-of-a-malformed-interim-as-render-s-edge-does.patch
# marks the 520 that replaces a backend's malformed interim answer as one
# of Cloudflare's own, so an HTTP/1.0 connection that asks for keep-alive
# serves its next request after it, as Render's hosts do (w8-routine/532).
#
# patches/0019-net-http-answer-purge-at-once-and-the-refusals-that-wait-for-a-body-once-it-has-arrived-as-render-s-edge-does.patch
# sends an answer a Handler marks with "Connection: keep-alive" at once
# over HTTP/1.1 too, never held for a body still on its way, and ends the
# connection after it unless the whole body came with the request, as
# Render's edge answers PURGE; error 1000, too many header fields and the
# 520 read the body first, as Cloudflare answers them once it has arrived
# and keeps the connection, over HTTP/1.0 that asks for keep-alive too, and
# the edge plugin reads it before its own such refusals (w8-routine/533).
#
# patches/0020-net-http-read-expect-as-render-s-edge-does.patch reads Expect
# as Render's edge reads it, as nginx does: an HTTP/1.1 request whose one
# Expect reads "100-continue" whole, in any case, gets 100 Continue as soon
# as it has been read, with a body or none, ahead of every answer but
# those of Cloudflare's front, which come with none. Any other Expect is
# served as though none were sent, where Go answered its own 417, and more
# than one Expect field gets the front's 400 page (w8-routine/534).
#
# patches/0021-net-http-write-an-http2-answer-s-header-in-the-order-render-s-edge-writes-it.patch
# writes every HTTP/2 answer's header in the order Render's hosts write
# it, in place of Go's sorted order with content-type, content-length and
# date last: date, content-type and content-length first, then the app's
# fields by name, server among them, and cf-cache-status and cf-ray last,
# cf-cache-status ahead of the content-encoding and the vary Cloudflare
# writes where it decodes a GET's answer's body and among the app's fields
# where it decodes another method's, as over HTTP/1.1, and an answer of
# Cloudflare's own in the order it reads over HTTP/1.1. Patch 0016's order
# moves to httpcommon, where both servers read it (w8-routine/536).
#
# patches/0022-net-http-write-a-static-site-s-answer-in-the-order-its-origin-lists.patch
# writes an answer whose Handler names, under the key "Edge Origin Order",
# the field in which its origin lists the order of its fields in that
# order, over HTTP/1.x and HTTP/2: Date, Content-Type, the framing and
# Connection first, the origin's fields as it lists them, any other by name
# and CF-RAY last, never the listing field. The edge plugin names it on a
# static site's route, whose origin, bex's static server, knows how
# Cloudflare's cache writes each of its answers: a file's Cache-Control
# first, the site's own answers with cf-cache-status and Server last
# (w8-routine/537).
#
# patches/0023-net-http-name-an-answer-s-fields-as-render-s-edge-names-them.patch
# writes the field names of an HTTP/1.x answer Render's origin sent, an
# app's or a static site's, which carries a Rndr-Id, or one of Render's own,
# which carries an X-Render-Routing, as Render's hosts write them: in lower
# case, as Render's proxy names them whatever case the app wrote, but for
# those Cloudflare spells itself (Date, Content-Type, the framing,
# Connection, Server, Set-Cookie, Content-Encoding, Age, Accept-Ranges and
# CF-RAY), and Cache-Control too unless Cloudflare's cache answers from a
# copy it held, a HIT, where a MISS reads Cache-Control. Cloudflare's own
# answers keep their spelling (w8-routine/538, w8-routine/551).
#
# patches/0024-net-http-httputil-answer-a-backend-that-starts-no-answer-in-time-as-render-s-edge-does.patch
# answers a backend that has started no answer when the transport's
# ResponseHeaderTimeout runs out, which the tenant edge's default
# ServersTransport sets to Render's 100 minutes, with Cloudflare's 524 and
# its header alone, as Render's hosts answer it, in place of the empty 502
# of traefik-patches/0001. The wait starts once the request has been
# written and ends with the answer's header, so an answer that has started,
# a stream and an upgraded connection keep no bound (w37/063).
#
# patches/0025-net-http-read-an-answer-the-edge-decoded-as-render-s-edge-writes-it.patch
# reads an answer the app encoded as one Render's edge decodes once it no
# longer carries the app's coding, the one traefik-patches/0005 marks it
# with, as when traefik-patches/0011 has decoded it and the compress
# middleware gzipped it again: Cloudflare's vary and Content-Encoding last,
# and a HEAD's answer that names the edge's gzip in place of the app's
# coding with that Content-Encoding after cf-cache-status, over HTTP/1.x and
# HTTP/2 (w8-routine/540).
#
# patches/0026-net-http-end-a-request-the-edge-cuts-with-no-tls-close-as-render-s-edge-does.patch
# ends an HTTP/1 request over TLS that patch 0015's gap cuts, or whose
# header has begun and runs out of time, with the TCP connection closed
# and no TLS close, as Render's edge ends each, where 0015 sent one; a
# connection that sends nothing of a request keeps its TLS close, as on
# Render (w8-routine/543).
#
# patches/0027-net-http-refuse-a-request-that-repeats-a-field-render-s-edge-reads-once-as-render-s-edge-does.patch
# refuses a request with more than one line of a field Render's edge,
# as nginx does, reads once (Authorization, Content-Length, Content-Range,
# Expect, If-Match, If-Modified-Since, If-None-Match, If-Range and
# If-Unmodified-Since), whatever the lines' values, with the front's 400
# page as soon as it reads the second, ahead of every answer but a request
# line's, and gives such an HTTP/2 stream the same page, where Go served a
# repeated content-length whose values agree and reset the stream for
# others (w8-routine/544).
#
# patches/0028-net-http-read-a-body-to-its-end-before-the-refusals-that-wait-for-it-as-render-s-edge-does.patch
# reads a request's body to its end, discarding it, before error 1000, too
# many header fields and the 520 of a cut-short escape, up to a byte past
# the 5000 MiB the edge plugin's hold passes on, as Render's edge answers
# each after the last byte of 16 MiB, where patch 0019 read 8 MiB, answered
# and ended the connection with the rest unsent (w8-routine/545).
#
# patches/0029-net-http-write-a-weakened-etag-and-an-answer-to-a-range-as-render-s-edge-writes-them.patch
# writes the weak ETag traefik-patches/0014 gives an answer Render's edge
# decodes where Cloudflare writes it, in the place of the Content-Encoding it
# took out, with cf-cache-status, where it sits among the app's fields, in
# the place of the app's ETag; and reads an answer to a GET with a Range, for
# which Cloudflare asks Render's proxy for the client's codings alone, as one
# it passes on as it came (w8-routine/548).
#
# patches/0030-net-http-write-a-stream-the-edge-typed-as-render-s-edge-writes-it.patch
# writes a stream traefik-patches/0016 marks, one with no type of the app's
# that Render's proxy types by its first piece and Cloudflare encodes itself,
# with cf-cache-status after the app's fields and then Cloudflare's
# Content-Encoding, over HTTP/1.x and HTTP/2 (w8-routine/552).
#
# patches/0031-net-http-read-a-body-before-the-refusals-that-wait-for-it-over-http-2-as-render-s-edge-does.patch
# reads a request's body before error 1000, too many header fields and the
# 520 of a cut-short escape over HTTP/2 too, as Render's edge does, where
# each came at once and the stream was reset; a body that stops coming has
# its stream reset by patch 0015's gap, with no answer. An HTTP/2 request
# that asks for 100 Continue carries a function that has none written, as
# that edge writes none, which these refusals and the edge plugin call; a
# Handler that does not call it keeps Go's 100 (w8-routine/553).
#
# patches/0032-net-http-write-cf-cache-status-in-the-place-of-a-field-render-s-edge-took-out.patch
# writes the cf-cache-status of an answer Render's edge decodes in the place
# of the field of the app's it took out: over HTTP/1.x, and over HTTP/2 to a
# method other than GET and HEAD, the ETag it weakened or dropped, or else
# the Content-Encoding; over HTTP/2 to a GET or a HEAD the Accept-Ranges it
# dropped, which traefik-patches/0018 marks, and after the app's fields with
# none (w8-routine/554).
#
# patches/0033-net-http-write-the-fields-render-s-edge-adds-in-the-places-of-those-it-took-out.patch
# places the ETag Render's edge weakens and the vary it adds the same way, and
# all three in an answer the app encoded, or that edge encodes itself, by the
# fields it took out there: the weak ETag where the Accept-Ranges stood, or
# after the app's fields with none, and cf-cache-status where the app's
# Content-Encoding did, or over HTTP/2 to a GET its ETag (w8-routine/558).
#
# patches/0034-net-http-write-a-static-site-s-cache-control-as-its-origin-lists-it.patch
# names the Cache-Control of a static site's file as the order its origin
# lists, patch 0022's, spells it: cache-control on a copy Cloudflare's cache
# has revalidated, and Cache-Control on the copy it stored until then, which
# read HIT alike, where patch 0023 lowered it on both (w8-routine/559).
#
# patches/0035-net-http-let-the-body-of-a-request-it-has-answered-finish-over-http-2-as-render-s-edge-does.patch
# lets the rest of a request's body come over HTTP/2 after an answer of
# Cloudflare's own that does not wait for it, PURGE's 400 and the front's
# pages, as Render's edge does: it opens the stream's window and closes the
# stream, where Go's server reset it with NO_ERROR, and discards DATA on any
# closed stream with no frame, the connection not idle while it comes. An
# app's early answer and the 413 keep the reset (w8-routine/561).
#
# patches/0036-net-http-read-which-answers-render-s-edge-decodes-from-the-edge-s-mark.patch
# reads the answers Render's edge decodes, whose cf-cache-status sits among
# the app's fields, from the mark traefik-patches/0022 gives them, where any
# answer whose Vary lists Accept-Encoding read as one, an image whose app sends
# that Vary itself among them (w8-routine/562).
#
# patches/0037-net-http-write-cf-cache-status-and-vary-where-render-s-edge-does-in-an-answer-the-app-encoded.patch
# writes the vary Render's edge adds to an answer the app encoded ahead of its
# cf-cache-status where both follow the app's fields, over HTTP/2 to a GET, and
# gives a HEAD's cf-cache-status, and the vary of an answer the app chunked, the
# places they read there, by whether the app named a length, which
# traefik-patches/0023 marks (w8-routine/563).
#
# patches/0038-net-http-answer-a-control-byte-in-a-field-s-value-over-http-2-as-render-s-edge-does.patch
# has Go's HTTP/2 server read a control byte in a field's value as it does over
# HTTP/1, where it reset the stream before it had noted the stream's id, so the
# request's body then ended the connection and the other requests on it: the
# empty 400, for a tab in the path and a space in the query too, or the front's
# 400 page for one in the method, the scheme, the host or the Content-Length
# and its 501 page for one in a Transfer-Encoding. A NUL, a CR and an LF still
# reset the stream, whose id the server now notes. A control byte in Expect, TE
# or Keep-Alive leaves the field out, over HTTP/1 too (w8-routine/566).
#
# patches/0039-net-http-place-the-fields-of-a-head-of-a-type-only-render-s-edge-encodes-as-that-edge-does.patch
# gives the fields Render's edge adds to a HEAD's answer it would encode itself,
# a font's, which traefik-patches/0024 marks, the places they read there: that
# answer has no Content-Encoding the edge took out (w8-routine/568).
#
# patches/0040-net-http-read-the-fields-of-an-http-2-request-as-render-s-edge-does.patch
# has Go's HTTP/2 server read a request's fields as Cloudflare's front does. It
# leaves out Connection, Keep-Alive, Proxy-Connection, Upgrade, TE, a
# Transfer-Encoding of "chunked" or "identity" and a field whose name holds a
# byte a name may not, where the server answered the first with a 400 of its own
# and reset the stream for the last. It answers a request with no path or host,
# a pseudo-header it does not know, a host or a length that is none, an unknown
# transfer coding or one beside a Content-Length, and a body that is not its
# length, with the front's pages, and serves a connection on that sends a frame
# on a stream no request opened. A second :authority, and a name that is Host,
# Content-Length, Transfer-Encoding or Connection but for such a byte, get the
# 400 page, where Render's edge serves the request (w8-routine/569).
#
# patches/0041-net-http-end-an-idle-http-2-connection-from-the-client-s-last-frame-as-render-s-edge-does.patch
# has Go's HTTP/2 server count IdleTimeout from the last frame the client sent,
# a PING among them, as Render's edge does, where it counted from the end of its
# last stream, so a client that pinged to keep its connection lost it
# (w8-routine/570).
#
# patches/0042-net-http-pass-on-the-fields-a-connection-names-and-leave-te-out-as-render-s-edge-does.patch
# keeps of an HTTP/1 request's Connection what it asks of the connection
# alone, "close" or "keep-alive" as nginx reads them, so Traefik's proxy finds
# no other field named in it and passes each on, and leaves TE and Keep-Alive
# out. It adds "Upgrade" for a request with an Upgrade, so a WebSocket opens
# whatever its Connection says, and leaves an Upgrade that holds "h2c" out
# with its HTTP2-Settings (w8-routine/572).
#
# patches/0043-net-http-read-a-request-s-host-two-faults-in-one-header-and-a-body-of-its-length-as-render-s-edge-does.patch
# reads a request's host as Cloudflare does: one that nginx refuses, "a,b" say,
# gets the 400 page, one whose port is no number that page with a ray, and one
# whose port is empty, 0 or past 65535 a 403, where each reached Traefik's
# router. Over HTTP/2 the first fault of a request's fields answers it, so a
# field that would reset the stream changes nothing after one the front refuses,
# an empty field name ends the connection, and a request is served once its body
# has its declared length, whether or not the client has ended the stream
# (w8-routine/573).
#
# patches/0044-net-http-end-an-http-2-frame-its-client-stopped-in-the-middle-of-as-render-s-edge-does.patch
# has Go's HTTP/2 server end a connection 30 s after the last byte of a frame
# that does not come whole, twice ReadGapTimeout, and reset a request whose
# header block takes over 15 s, as Render's edge does, where it waited until the
# idle timeout. A request's body has 15 s from its last byte, where it had them
# from its last whole DATA frame, so a slow client's 1 MiB frame lost its
# request (w8-routine/574).
#
# patches/0045-net-http-httputil-open-a-websocket-and-name-its-answer-as-render-s-edge-does.patch
# opens a WebSocket with a web service, which the edge plugin marks, as Render's
# proxy does: the app reads a GET of version 13 with no body and a key of the
# edge's, a client whose handshake is none a 400 or a 405, and the client the
# 101 Render's edge writes. An answer that is no 101 to a request with an
# Upgrade names the origin's fields as that proxy names them over HTTP/1.1, a
# WebSocket's with no Rndr-Id, and a cut-short escape beside one gets that
# proxy's 400. Connection does not count against the 256 header fields. Render's
# edge cuts the body of a refused WebSocket at 1,024 bytes, and bex passes it on
# whole (w8-routine/576).
#
# patches/0046-net-http-answer-a-host-the-edge-does-not-serve-and-read-an-absolute-form-target-s-host-as-render-s-edge-does.patch
# serves over TLS only a host the certificate the connection was given names,
# and answers any other, an address among them, with Cloudflare's 403 page. It
# sets the one host an absolute-form request is for, the Host field's where the
# edge serves it and the target's otherwise, before Traefik reads it. A
# certificate that does not name the client's own server name, the default one
# say, refuses nothing: Traefik's routes decide (w8-routine/577).
#
# patches/0047-net-http-reset-an-http-2-stream-whose-client-opens-no-window-as-render-s-edge-does.patch
# has Go's HTTP/2 server reset a stream whose answer has waited 60 s for a
# window, four times ReadGapTimeout, as Render's edge does, where it held the
# stream and the app's connection until the client's ended. They count from the
# last byte that went out, or that the app sent, which ReverseProxy has the
# kernel say (w8-routine/578).
#
# patches/0048-net-http-httputil-offer-no-websocket-extension-join-cookie-lines-and-refuse-too-many-fields-as-render-s-edge-does.patch
# has the WebSocket the edge opens with a web service offer the app no
# extension, so none is compressed, and name Go's User-Agent where the client
# names none; joins the lines of a Cookie into one over HTTP/1 too; and answers
# a request with more header fields than the server keeps, Traefik's 500, with
# Cloudflare's empty 400 on a kept connection, where Go wrote a 431
# (w8-routine/580).
#
# patches/0049-net-http-close-an-http-2-connection-whose-client-does-not-read-its-socket-as-render-s-edge-does.patch
# has Go's HTTP/2 server close a connection whose client has acknowledged
# nothing for 120 s, eight times ReadGapTimeout, of a write that waits for it, as
# Render's edge does, where it held the connection and the app's for as long as
# the client stayed. The kernel says what the client acknowledged, so one that
# reads slowly keeps its connection (w8-routine/582).
#
# patches/0050-net-http-answer-the-host-of-a-request-with-a-cut-short-escape-first-and-give-that-escape-s-400-no-length-as-render-s-edge-does.patch
# has the server ask the routes (Server.EdgeTakesHost) about the host of a
# request it answers itself, so that on port 80 a cut-short escape or too many
# header fields for a host the edge does not serve reads error 1001 or 1003, as
# any other request for it does. It reads the host of an absolute-form target
# whose path does not parse, gives the escape's plain-text 400 once the body has
# come and with no length, and answers an address ahead of PURGE's 400
# (w8-routine/584).
#
# patches/0051-net-http-leave-the-fragment-of-a-target-out-and-refuse-a-byte-past-ascii-in-one-as-render-s-edge-does.patch
# cuts a request's target at its first "#" before it is parsed, over HTTP/1 and
# HTTP/2, so no handler or app sees a fragment, where Traefik answered /a#b with
# an empty 400 and passed /a?q=1#b on; and answers a byte past ASCII in a target
# with Cloudflare's empty 400, as a control byte in one (w8-routine/587).
#
# patches/0052-net-http-read-the-target-of-a-request-line-before-its-version-as-render-s-edge-does.patch
# answers a method or a target Cloudflare's front cannot read (get, foo, *,
# http:/x) with its 400 page and that page's header when no version follows or
# one past 1 does; reads /%e in an HTTP/0.9 request, answers one that names a
# host the edge serves over TLS as on port 80, and a space in its query with
# nothing there; and takes a host in brackets that is no address as one the edge
# does not serve (w8-routine/589).
#
# patches/0053-net-http-answer-a-request-line-or-a-host-the-edge-refuses-as-its-line-ends-as-render-s-edge-does.patch
# answers a request line or a Host Cloudflare's front refuses as its line ends,
# and a method, a scheme, a host, a version, or a NUL in a field, at the byte
# that has the front refuse it, where the server waited for the header; and a
# header with no Host, or a Content-Length that is none, and TRACE ahead of an
# unknown transfer coding's 501 page, which waits for a declared body
# (w8-routine/592).
#
# patches/0054-net-http-write-the-path-of-a-target-with-a-space-in-it-again-as-render-s-edge-does.patch
# writes the path of a target with a space anywhere in it again, decoded,
# cleaned and escaped, as Cloudflare's front does, where the server wrote a space
# as %20 and refused a byte past ASCII beside it; and answers a NUL or a bare CR
# past the server's buffer as it comes (w8-routine/594).
#
# patches/0055-net-http-write-a-listed-field-s-name-as-its-origin-spells-it-as-render-s-edge-does.patch
# writes the name of any field an origin lists, patch 0022's order, as that list
# spells it, where patch 0034 did so for Cache-Control alone: in lower case as it
# is, and in capitals as Cloudflare spells a field it adds, the Vary of an
# external rewrite's answer whose destination sent none (w8-routine/597).
#
# patches/0056-net-http-write-a-location-that-names-no-path-from-the-root-ahead-of-the-others-over-http-2-as-render-s-edge-does.patch
# writes one Location of an HTTP/2 answer right after date, content-type and
# content-length, ahead of the origin's other fields, as Render's edge does: the
# last that does not start with a slash (w8-routine/599).
#
# patches/0057-net-http-write-a-103-early-hints-over-http-2-when-the-proxy-hands-over-a-page-s-links-as-render-s-edge-does.patch
# gives an HTTP/2 GET and HEAD a function that writes a 103 Early Hints at once,
# one Link field and no other, and names "earlyhints" in the Server-Timing of the
# answer that follows, as Render's edge does (w8-routine/m1006).
#
# patches/0058-net-http-answer-http-2-s-client-preface-without-tls-as-a-line-it-refuses-as-render-s-edge-does.patch
# answers HTTP/2's client preface where no HTTP/2 was agreed, PRI * HTTP/2.0, at
# its "*" with Cloudflare's 400 page, as any other "*", and closes the connection,
# where it waited for the header and kept the connection beside a Host.
#
# traefik-patches/ holds bex's patches to Traefik's own source, for an answer
# Traefik's handlers write, not Go's server:
#
# traefik-patches/0001-proxy-httputil-answer-a-failed-round-trip-as-render-s-proxy-does.patch
# has the proxy's ErrorHandler answer every round trip that fails as Render's
# proxy, Go's httputil.ReverseProxy with its default, does: an empty 502, in
# place of Traefik's 500, 502 or 504 with its reason phrase as the body. A
# client that went away keeps 499 (w8-routine/517).
#
# traefik-patches/0002-server-give-the-connection-each-wrapper-holds.patch
# has the connection wrappers Traefik hands Go's server, the router's
# peekConn, the entrypoint's trackedConnection and the PROXY protocol's
# writeCloserWrapper, give the connection each holds with NetConn, so that
# patch 0011 reaches the socket it resets (w8-routine/m997).
#
# traefik-patches/0003-middlewares-compress-vary-an-answer-by-its-type-as-render-s-proxy-does.patch
# has the compress middleware give an answer the Vary Render's proxy gives
# it: Accept-Encoding, after the app's own values, on every answer of a type
# the middleware compresses, whatever the request named, its method or its
# status, and on no other answer, an image, a byte stream and an answer with
# no type among them, where the encoding handlers added it to every request
# they took and to no other (w8-routine/522).
#
# traefik-patches/0005-middlewares-compress-give-an-answer-the-app-encoded-cloudflare-s-vary-and-a-204-render-s-proxy-s-brotli.patch
# has the proxy mark an answer the app encoded, its Content-Encoding passed
# on or the gzip the transport asked for and decoded, and the compress
# middleware give it the Vary Render's edge gives it: Cloudflare's
# accept-encoding, in lower case, on every such answer but a HEAD's, whatever
# its type, after the app's values or as a field of its own, and none of
# Render's proxy's; and give a 204 of a type it compresses the
# "Content-Encoding: br" Render's proxy gives it (w8-routine/528).
#
# traefik-patches/0004-server-give-an-entrypoint-s-server-the-header-and-body-gap-timeouts.patch
# gives an entrypoint's respondingTimeouts readHeaderTimeout, Go's
# Server.ReadHeaderTimeout, and readGapTimeout, patch 0015's
# Server.ReadGapTimeout, which the tenant entrypoints set to Render's 15
# seconds (w37/m1148).
#
# traefik-patches/0006-middlewares-compress-gzip-an-answer-only-at-the-statuses-render-s-edge-gzips.patch
# has the gzip handler encode an answer only when its status is 200, 403 or
# 404, as Render's edge, Cloudflare, gzips, so a 302, 401, 405, 406, 418 or
# 500 with a body reaches a client that takes gzip as the app wrote it; the
# answer's first final WriteHeader decides, through gzhttp's
# No-Gzip-Compression, which the gzip handler takes out of the header
# (w8-routine/529).
#
# traefik-patches/0007-middlewares-compress-type-an-answer-as-render-s-proxy-does.patch
# has the compress middleware give an answer with a body and no
# Content-Type the type Go's server sniffs, as Render's proxy, a Go server,
# gives it, before the encoding handlers and the Vary read the type: it holds
# the header until 512 bytes of body, a flush, a hijack or the handler's
# return, so a header flushed before any body goes out with none
# (w8-routine/530).
#
# traefik-patches/0008-middlewares-compress-frame-an-answer-as-render-s-edge-does.patch
# has the compress middleware frame an answer that came through a web
# service's route as Render's edge frames it: with no length, chunked over
# HTTP/1.1, when its type is one the middleware compresses and the client
# does not take Brotli, as Cloudflare decodes Render's proxy's Brotli for
# it, a HEAD's and an empty one too, and chunked when the app sent it with
# no length, which the gzip handler held until Go's server gave it one; an
# image, a byte stream, a partial answer, an answer the app encoded and a
# suspended service's answer keep their length (w8-routine/531).
#
# traefik-patches/0009-server-end-an-entrypoint-s-upgraded-connections-early-in-its-drain.patch
# gives an entrypoint's lifeCycle upgradedGraceTimeOut: in a drain, each
# connection Go's server hijacked, a WebSocket, is closed that long after
# the drain began, and one hijacked later at once, while requests keep
# graceTimeOut, as Cloudflare's code releases end WebSockets and let a
# request in flight finish (w37/m1149).
#
# traefik-patches/0010-server-keep-the-metrics-entrypoint-until-the-others-have-drained.patch
# shuts the entrypoint that serves the Prometheus metrics down only once
# the others have drained: bex_edge_drained then reads 1, and the
# entrypoint serves until a scrape has read it, or 30 s, so what a
# draining edge pod served is counted where a scrape reads it
# (w37/m1149).
#
# traefik-patches/0011-proxy-httputil-decode-an-answer-the-app-encoded-as-render-s-edge-does.patch
# has the proxy decode an answer the app encoded as Render's edge,
# Cloudflare, does: gzip or br to a client that does not take them, and
# deflate and zstd to every client, gzipped again by the compress middleware
# for a client that takes gzip and passed on with no length, and a HEAD's
# with no Content-Encoding and no length, or gzip to a client that takes it;
# a coding Cloudflare does not know and a partial answer pass on as they
# came, and a body that does not decode from its first bytes as the bytes it
# came with, but a deflate one to a client that takes gzip as it came. The
# proxy asks the app for gzip where Go's transport would, so the transport
# decodes nothing itself (w8-routine/540).
#
# traefik-patches/0012-metrics-hand-the-drain-to-a-plugin-s-meter-through-a-file.patch
# writes the file BEX_EDGE_DRAINED_FILE names once the entrypoints but the
# metrics one have drained, and keeps the metrics entrypoint until the
# WebSocket egress plugin's meter, which serves its own listener, has been
# scraped reading it too, so a draining edge pod's WebSocket egress is
# counted where a scrape reads it (w37/064).
#
# traefik-patches/0013-middlewares-compress-proxy-httputil-hold-the-codecs-memory-to-a-budget.patch
# takes what every open answer's gzip writer, or brotli or zstd decoder, holds
# from one budget of 256 MiB for the process, a quarter of it a workspace's at
# most. Past half of either an answer is gzipped by a lighter writer, and one
# the app encoded passes on as it came; past the whole it goes uncompressed.
#
# traefik-patches/0014-middlewares-compress-weaken-the-etag-of-an-answer-render-s-edge-decodes.patch
# has the compress middleware drop the Accept-Ranges and weaken the strong
# ETag of an answer Render's edge decodes for the client, its proxy's Brotli
# or the app's own coding, a HEAD's too, and leave both as the app sent them
# on every other, one to a client that takes Brotli among them; and pass an
# answer to a GET with a Range on with its length and, to a client that takes
# neither gzip, br nor deflate, no Vary (w8-routine/548).
#
# traefik-patches/0015-proxy-httputil-check-a-br-body-before-it-passes-on-to-a-client-that-takes-br.patch
# has the proxy read the start of a br answer for a client that takes br too,
# before its header goes out, and pass a body that does not decode on as the
# bytes it came with, no longer named br, which the compress middleware gzips
# for a client that takes gzip, as Cloudflare encodes them again; a gzip body
# to a client that takes gzip still passes on unread (w8-routine/550).
#
# traefik-patches/0016-middlewares-compress-pass-a-stream-with-no-type-on-as-render-s-edge-does.patch
# has the compress middleware give a stream it types by its first piece no
# Vary of that type, as Render's proxy gives it none, and send the header of a
# stream with no type whose first piece lags at once, and its body as the app
# wrote it, where the gzip handler held both and gzipped them by its own sniff
# (w8-routine/552).
#
# traefik-patches/0017-server-service-end-an-answer-that-sends-nothing-for-the-gap-as-render-s-edge-does.patch
# gives the forwarding timeouts responseGapTimeout: each read of a response's
# body, once its header has come, waits that long for the app, and when one
# runs out the answer ends there as if whole and the app's connection closes,
# as Render's edge ends an answer that sends nothing for 6,000 s; an upgraded
# connection whose app sends nothing that long closes, the client's with it,
# as Render's edge ends such a WebSocket; one that keeps sending is not cut,
# and the time spent passing bytes on to a slow client does not count
# (w37/071).
#
# traefik-patches/0018-middlewares-compress-mark-an-answer-whose-accept-ranges-or-etag-it-drops.patch
# has the compress middleware leave a key with no value, which no server
# writes, for the Accept-Ranges and the ETag it drops, for Go's server to
# place cf-cache-status by (patches/0032, w8-routine/554).
#
# traefik-patches/0019-middlewares-compress-leave-an-answer-with-no-transform-as-render-s-edge-does.patch
# has the compress middleware leave an answer whose Cache-Control lists
# no-transform uncompressed where Render's edge, Cloudflare, would encode it:
# for a client that takes gzip and no Brotli, and one the app encoded and the
# proxy decoded for every client; a client that takes Brotli and a GET with a
# Range still read the gzip that stands for Render's proxy's coding, which does
# not look at the field (w8-routine/555).
#
# traefik-patches/0020-middlewares-compress-proxy-httputil-read-any-coding-as-naming-none-as-render-s-edge-does.patch
# has the proxy and the compress middleware read "*" in an Accept-Encoding as
# naming no coding, as Render's edge does: an answer the app encoded is decoded
# for a client that names none of its coding, "*" or not, and a HEAD's then
# names no gzip (w8-routine/557).
#
# traefik-patches/0021-middlewares-compress-send-a-header-flushed-before-its-body-at-once-as-render-s-edge-does.patch
# has the compress middleware send a header flushed before its body at once to
# a client that takes gzip too, where the gzip handler held it for the first
# piece: one it does not gzip as the app wrote it, an event stream's among
# them, and one it gzips with its Content-Encoding (w8-routine/560).
#
# traefik-patches/0022-middlewares-compress-mark-an-answer-whose-body-render-s-edge-decodes.patch
# has the compress middleware mark an answer whose body Render's edge decodes,
# by its type and what the request named, under a key no server writes, for
# Go's server (patches/0036, w8-routine/562).
#
# traefik-patches/0023-proxy-httputil-mark-an-answer-the-app-encoded-that-came-with-no-length.patch
# has the proxy mark an answer the app encoded that came with no
# Content-Length, chunked or to a HEAD, under a key no server writes, for Go's
# server (patches/0037, w8-routine/563).
#
# traefik-patches/0024-middlewares-compress-encode-an-answer-by-the-list-of-the-server-of-render-s-edge-that-encodes-it.patch
# has the compress middleware read from an included content type's "encoder"
# parameter which server of Render's edge encodes it, Render's proxy or
# Cloudflare, or with none both: a font or a JSON:API document, which only
# Cloudflare encodes, is gzipped with no Vary and its HEAD names that gzip, and
# CSV, which only the proxy encodes, reads in no coding to a client that takes
# gzip and no Brotli (w8-routine/568).
#
# traefik-patches/0025-proxy-httputil-pass-http2-settings-on-when-no-h2c-upgrade-is-asked-for-as-render-s-edge-does.patch
# passes HTTP2-Settings on to the app like any other field, where Traefik took
# it out of every request; one that asks for h2c still loses it with its
# Upgrade (w8-routine/572).
#
# traefik-patches/0026-middlewares-metrics-take-the-code-of-a-series-from-a-fixed-set.patch
# takes the code of the entry point, router and service series from the set
# that labels the request log's lines (docs/ADR010-observability.md § Log
# labels): a listed status code its own, any other its class ("4xx"). Every
# request, second and byte is counted as before.
#
# traefik-patches/0027-server-router-answer-a-host-no-router-takes-as-render-s-edge-does.patch
# answers a request no router takes as Render's edge answers a host it does not
# serve, Cloudflare's 403 page over TLS and its error 1001 or 1003 on port 80,
# where it read "404 page not found" (w8-routine/577).
#
# traefik-patches/0028-tcp-give-the-connection-under-a-tls-one.patch
# has the wrapper Traefik puts under a TLS connection give the one it holds with
# NetConn too, as patch 0002's do, so that patches/0049 reaches the socket of an
# HTTP/2 connection and patch 0009 the WebSockets it ends in a drain
# (w8-routine/582).
#
# traefik-patches/0029-server-server-router-say-which-hosts-an-entrypoint-s-routers-take.patch
# has an entrypoint's server ask its routers whether one takes a request for "/"
# of a host, for patches/0050. Their rules alone read the request, no middleware
# or service (w8-routine/584).
#
# traefik-patches/0030-proxy-httputil-remember-a-page-s-links-and-have-them-sent-before-the-app-is-asked-as-render-s-edge-does.patch
# has the proxy remember the preload, preconnect and prefetch links a page's last
# answer named, on a route whose service the edge plugin names, and hand them to
# patches/0057's function before it asks the app, as Render's edge does. A link
# the app may have given one visitor alone it does not remember, where that edge
# sends it to all. It holds 64 KiB a service and 32 MiB in all (w8-routine/m1006).
#
# traefik-patches/0031-middlewares-compress-proxy-httputil-pace-what-the-decoders-write.patch
# has an answer the proxy decodes wait once its workspace, or the process, has
# decoded more than its rate lets through: 256 MiB at once and 100 MiB a second
# past them for a workspace, 512 MiB and 300 MiB a second in all. What the
# client reads is the same. The proxy takes the workspace the edge plugin names
# on a route with no compress middleware too.
#
# traefik-patches/0032-server-speak-no-http-2-without-tls-as-render-s-edge-does.patch
# has an entrypoint speak HTTP/2 over TLS alone, as Render's edge does, where it
# spoke it on port 80 to a client that opens with the preface patches/0058
# answers.
#
# traefik-patches/0033-server-end-a-drain-when-as-many-newer-pods-drain-on-its-node.patch
# ends a pod's drain, as at graceTimeOut, once as many newer pods drain on its
# node as BEX_EDGE_MAX_DRAINING says, so that edge rolls close to one another
# leave the next new pod its room, and gives the memory a draining pod no longer
# uses back to the node (w37/m1149).
#
# Each patch comes out once Go or Traefik lets a server give these answers
# itself.
#
# The build mirrors the release's own: CGO_ENABLED=0, -trimpath, the version,
# codename and date ldflags, and the web UI the release embeds, taken from its
# source archive. The toolchain is the Go the release binary reports, with the
# patches applied to its own tree, which the go command compiles net/http
# from, and Traefik's source is the release's commit with traefik-patches/
# applied. The runtime stage is the release image itself, so everything else in
# it (Alpine, the CA certificates, the entrypoint) is the release's own; only
# /usr/local/bin/traefik is replaced.
#
# Build (CI: .github/workflows/traefik-image.yml):
#   docker buildx build --platform linux/amd64,linux/arm64 deploy/traefik

# Cross-compiles on the build host's platform. Only the last step reads the
# target, so a two-platform build patches, tests and fetches once.
FROM --platform=$BUILDPLATFORM golang:1.27.3-bookworm@sha256:dc0963f32053e4bc451d24d87e3892d42d01021b61f093e98eb95c0352bb84b0 AS builder
ENV GOTOOLCHAIN=local CGO_ENABLED=0
COPY UPSTREAM /bex/UPSTREAM
COPY patches/ /bex/patches/
# The toolchain is UPSTREAM's Go, and a patch that no longer applies to its
# tree fails the build.
RUN . /bex/UPSTREAM \
    && { [ "$(go env GOVERSION)" = "go${GO_VERSION}" ] || { echo "the builder's Go is $(go env GOVERSION), UPSTREAM says go${GO_VERSION}" >&2; exit 1; }; } \
    && cd "$(go env GOROOT)" \
    && for patch in /bex/patches/*.patch; do \
      git apply --check "$patch" && git apply "$patch" || { echo "$patch does not apply" >&2; exit 1; }; \
    done
# The patched packages' tests, upstream's and the patches' own.
RUN --mount=type=cache,target=/root/.cache/go-build \
    go vet net/http net/http/internal/... && go test net/http/...
WORKDIR /src/traefik
# The release tag must still name the reviewed commit.
RUN . /bex/UPSTREAM \
    && git init -q . \
    && git remote add origin https://github.com/traefik/traefik \
    && git fetch -q --depth 1 origin "refs/tags/v${TRAEFIK_VERSION}:refs/tags/v${TRAEFIK_VERSION}" \
    && tagged="$(git rev-parse "v${TRAEFIK_VERSION}^{commit}")" \
    && { [ "$tagged" = "$TRAEFIK_COMMIT" ] || { echo "v${TRAEFIK_VERSION} is $tagged, UPSTREAM says $TRAEFIK_COMMIT" >&2; exit 1; }; } \
    && git -c advice.detachedHead=false checkout -q "$TRAEFIK_COMMIT"
# The release builds its web UI outside git; the release's source archive
# carries it, read by checksum.
RUN . /bex/UPSTREAM \
    && curl -fsSL --retry 3 -o /tmp/src.tar.gz "https://github.com/traefik/traefik/releases/download/v${TRAEFIK_VERSION}/traefik-v${TRAEFIK_VERSION}.src.tar.gz" \
    && echo "${TRAEFIK_SRC_SHA256}  /tmp/src.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/src.tar.gz ./webui/static \
    && rm /tmp/src.tar.gz
# go mod download retries (3 attempts, backoff): one proxy.golang.org timeout
# must not fail the build (deploy/opensandbox/controller.Dockerfile).
RUN n=0; until go mod download; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done
# bex's patches to Traefik's source: one that no longer applies to the
# release's commit fails the build, and the patched packages' tests run on
# the patched Go.
COPY traefik-patches/ /bex/traefik-patches/
RUN for patch in /bex/traefik-patches/*.patch; do \
      git apply --check "$patch" && git apply "$patch" || { echo "$patch does not apply" >&2; exit 1; }; \
    done
RUN --mount=type=cache,target=/root/.cache/go-build \
    go vet ./pkg/codecbudget/ ./pkg/muxer/http/ ./pkg/proxy/... ./pkg/server/ ./pkg/server/router/ ./pkg/server/router/tcp/ ./pkg/server/service/ ./pkg/middlewares/compress/ ./pkg/middlewares/metrics/ ./pkg/observability/metrics/ \
    && go test ./pkg/codecbudget/ ./pkg/server/router/ ./pkg/proxy/... ./pkg/middlewares/compress/ ./pkg/middlewares/metrics/ ./pkg/observability/metrics/ \
    && go test -run 'TestEntrypointWrappersGiveTheSocket|TestPeekConnGivesTheConnection|TestTLSConnGivesTheConnection|TestEntrypointReadGapTimeout|TestEntrypointUpgradedGraceTimeOut|TestStopLastServesMetricsThroughTheDrain|TestStopLastWaitsForAPluginMeter|TestShutdown|TestEntrypointAsksItsRoutesForAHost|TestEntrypointSpeaksNoHTTP2WithoutTLS|TestDrainLimit|TestNewDrainLimit' ./pkg/server/ ./pkg/server/router/tcp/ \
    && go test -run 'ResponseGapTimeout|TestDisableHTTP2|TestKeepConnectionWhenSameConfiguration' ./pkg/server/service/
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build . /bex/UPSTREAM \
    && date="$(TZ=UTC git log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ "$TRAEFIK_COMMIT")" \
    && version=github.com/traefik/traefik/v3/pkg/version \
    && GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath -o /out/traefik \
      -ldflags "-s -w -X $version.Version=${TRAEFIK_VERSION} -X $version.Codename=${TRAEFIK_CODENAME} -X $version.BuildDate=${date}" \
      ./cmd/traefik

# The release image of UPSTREAM's TRAEFIK_VERSION, by index digest.
FROM traefik:v3.7.17@sha256:30ff62491aacdb862ceb8c9edcf2627da638d7deafdd4b6dab32fe34f8aa3e90
COPY --from=builder --chmod=0755 /out/traefik /usr/local/bin/traefik
LABEL org.opencontainers.image.source="https://github.com/bex-co/bex" \
      org.opencontainers.image.base.name="docker.io/library/traefik:v3.7.17@sha256:30ff62491aacdb862ceb8c9edcf2627da638d7deafdd4b6dab32fe34f8aa3e90"
