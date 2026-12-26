FROM oven/bun:1.4.5-alpine AS dependencies
WORKDIR /app
COPY package.json bun.lock ./
RUN bun install --frozen-lockfile

FROM dependencies AS development
# Runs as uid 1000 so files written to the bind mount are not owned by root.
# The node_modules volume copies this ownership when Docker creates it.
RUN chown -R bun:bun /app
USER bun
COPY --chown=bun:bun . .
EXPOSE 3000
CMD ["bun", "run", "dev", "--host", "0.0.0.0"]

FROM dependencies AS build
# Empty means same-origin: the browser calls /api through the gateway.
ARG VITE_API_URL=""
ENV VITE_API_URL=$VITE_API_URL \
    NITRO_PRESET=node-server
COPY . .
RUN bun run build

FROM oven/bun:1.4.5-alpine AS production
ENV NODE_ENV=production \
    HOST=0.0.0.0 \
    PORT=3000
WORKDIR /app
COPY --from=build --chown=bun:bun /app/.output ./.output
USER bun
EXPOSE 3000
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
    CMD wget -q -O /dev/null http://127.0.0.1:3000/ || exit 1
CMD ["bun", ".output/server/index.mjs"]
