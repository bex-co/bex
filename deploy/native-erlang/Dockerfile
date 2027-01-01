# One Erlang/OTP release compiled for the common base (docs/ADR060 D7,
# w8-routine/m1007). Most official Erlang and Elixir images are on a newer
# Debian, so a native build cannot take their Erlang, compiling the release in
# the customer's build took five minutes, and each of those images is eight times
# the size of this one (w8-routine/634). native-image-copies.yml builds this
# once for each release, on GitHub's runners, and native-images.json names it by
# digest beside the official image it stands for.
#
# It has Erlang's /usr/local and the system it was compiled on, and nothing else.

# The common base every native build ends on (nativeCommonBase).
ARG BASE
# The official image whose applications, drivers and headers it has to have.
ARG OFFICIAL

FROM ${OFFICIAL} AS official

FROM ${BASE} AS erlang
ARG RELEASE
ARG SOURCE_SHA256
# The step a build runs for a release bex has not prepared, from the source
# with that checksum. It fails unless the result has all that the official
# image's Erlang has.
RUN --mount=type=bind,from=official,source=/usr/local/lib/erlang,target=/opt/bex-otp-reference,readonly \
  /usr/libexec/bex-native/build-otp "$RELEASE" "$SOURCE_SHA256"
# What links against the base loads there: wxe_util is wx's driver.
RUN --network=none erl -noshell -eval ' \
  [{module, M} = code:ensure_loaded(M) || M <- [wx, wxe_util, observer, ssl, crypto, asn1rt_nif]], \
  {ok, _} = application:ensure_all_started(ssl), \
  io:format("~s on ~p~n", [erlang:system_info(system_version), crypto:info_lib()]), halt(0).' \
  && ! find /usr/local/lib/erlang -name '*.so' -exec ldd {} + | grep 'not found'

FROM scratch
COPY --link --from=erlang /usr/local/ /usr/local/
COPY --link --from=erlang /usr/lib/os-release /usr/lib/os-release
