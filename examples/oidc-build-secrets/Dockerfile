# Fixture for w41/m6: a Dockerfile build reads the service's Managed OIDC
# tokens as BuildKit secrets, one id per provider, as Render passes them
# (render.com/docs/docker-secrets, docs/ADR116-managed-oidc.md D12 and D13).
# For each id it prints the token's aud and the first 16 characters of its
# signature, never the token, and nothing of a token reaches the image.
FROM busybox:1.37.0@sha256:bdf57e528e45e4433820e045b29b4597825a1c9e38353532d90a01445013f82e
RUN --mount=type=secret,id=aws.jwt \
    --mount=type=secret,id=gcp.jwt \
    --mount=type=secret,id=anthropic.jwt \
    --mount=type=secret,id=openai.jwt \
    --mount=type=secret,id=mongodb-atlas.jwt \
    for id in aws.jwt gcp.jwt anthropic.jwt openai.jwt mongodb-atlas.jwt; do \
      f=/run/secrets/$id; \
      if [ ! -s "$f" ]; then echo "OIDC_BUILD $id absent"; continue; fi; \
      p=$(cut -d. -f2 "$f" | tr '_-' '/+'); \
      while [ $((${#p} % 4)) -ne 0 ]; do p="$p="; done; \
      aud=$(printf %s "$p" | base64 -d | sed -n 's/.*"aud":"\([^"]*\)".*/\1/p'); \
      echo "OIDC_BUILD $id aud=$aud sig16=$(cut -d. -f3 "$f" | cut -c1-16)"; \
    done && \
    mkdir -p /www && echo ok >/www/index.html
EXPOSE 10000
CMD ["sh", "-c", "exec httpd -f -v -p \"${PORT:-10000}\" -h /www"]
