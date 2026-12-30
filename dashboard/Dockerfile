# The backend's GraphQL schema, which the build generates src/graphql/ from. It
# is outside this context, so the build passes its directory as a named context,
# which replaces this stage. Without one, this stage runs and says so.
FROM node:22.23.4-alpine@sha256:fe4f6d74e20370acb04ad889077d14d0f64a9c8ea6a42bc60cddf1e844699914 AS graphql-schema
RUN echo "The dashboard image needs the backend's GraphQL schema: from dashboard/, add --build-context graphql-schema=../lego/backend/internal/api/testdata" >&2; exit 1

# Build stage
FROM node:22.23.4-alpine@sha256:fe4f6d74e20370acb04ad889077d14d0f64a9c8ea6a42bc60cddf1e844699914 AS builder

WORKDIR /app

# Copy package files
COPY package.json .yarnrc.yml ./
COPY yarn.lock* ./

# Install dependencies (need devDependencies for building)
RUN corepack enable && yarn install --frozen-lockfile

# Copy source files
COPY . .

COPY --from=graphql-schema schema.graphql /graphql-schema/
ENV SCHEMA_JSON=/graphql-schema/schema.graphql

# Build arg for API URL (required at build time)
ARG VITE_API_URL
ENV VITE_API_URL=$VITE_API_URL

# Optional: Internal API URL for SSR (defaults to VITE_API_URL if not set)
ARG VITE_SSR_API_URL
ENV VITE_SSR_API_URL=$VITE_SSR_API_URL

# Optional: bex-api as API clients reach it, shown in code samples, and the
# agent-session stream's origin (both default to VITE_API_URL's)
ARG VITE_PUBLIC_API_URL
ENV VITE_PUBLIC_API_URL=$VITE_PUBLIC_API_URL
ARG VITE_AGENT_STREAM_URL
ENV VITE_AGENT_STREAM_URL=$VITE_AGENT_STREAM_URL

# Build arg for Ory Kratos public API (required at build time — docs/ADR012-auth.md)
ARG VITE_KRATOS_PUBLIC_URL
ENV VITE_KRATOS_PUBLIC_URL=$VITE_KRATOS_PUBLIC_URL

# Optional: in-cluster Kratos URL for SSR (defaults to VITE_KRATOS_PUBLIC_URL)
ARG VITE_KRATOS_SSR_URL
ENV VITE_KRATOS_SSR_URL=$VITE_KRATOS_SSR_URL

# Hydra public issuer — baked into the mint-dialog exchange copy (w4/m105)
ARG VITE_OAUTH_ISSUER
ENV VITE_OAUTH_ISSUER=$VITE_OAUTH_ISSUER

# Optional: GA4 measurement ID (public, not a credential); unset loads no GA
ARG VITE_GA_MEASUREMENT_ID
ENV VITE_GA_MEASUREMENT_ID=$VITE_GA_MEASUREMENT_ID

# Public signing identities for verified mobile invitation links. Both are
# optional together: absent keeps the association documents valid but disabled;
# a partial or malformed configuration fails the build. These values identify
# signing certificates and are not credentials.
ARG BEX_MOBILE_APPLE_TEAM_ID
ENV BEX_MOBILE_APPLE_TEAM_ID=$BEX_MOBILE_APPLE_TEAM_ID
ARG BEX_MOBILE_ANDROID_SHA256_CERT_FINGERPRINTS
ENV BEX_MOBILE_ANDROID_SHA256_CERT_FINGERPRINTS=$BEX_MOBILE_ANDROID_SHA256_CERT_FINGERPRINTS

# Build the application (produces .output/)
RUN yarn build

# The serving contract, checked on the tree that ships: this context differs
# from a checkout (.dockerignore drops .gitignore, the docs and the tests), so
# CI's run on its own build cannot vouch for this one. An image whose HTML
# links a stylesheet the build did not emit fails here (w3-routine/255).
RUN yarn test:built-server

# Runtime stage
FROM node:22.23.4-alpine@sha256:fe4f6d74e20370acb04ad889077d14d0f64a9c8ea6a42bc60cddf1e844699914

WORKDIR /app

ENV NODE_ENV=production
ENV PORT=3000

# The server only needs the Node runtime. Drop npm/corepack from the final
# image so their unused dependency trees do not add executable attack surface
# (npm bundled a vulnerable node-tar even though the app lockfile was fixed).
RUN rm -rf /usr/local/lib/node_modules/npm /usr/local/lib/node_modules/corepack \
      /opt/yarn-v1.22.22 && \
    rm -f /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack \
      /usr/local/bin/yarn /usr/local/bin/yarnpkg /usr/local/bin/pnpm /usr/local/bin/pnpx

# Copy built output, owned by root: the server only reads it.
COPY --from=builder /app/.output ./.output

USER node

EXPOSE 3000

CMD ["node", ".output/server/index.mjs"]
