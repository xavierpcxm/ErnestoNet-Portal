# Cross-compile for MikroTik hEX E50UG / RouterOS container arm64
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY backend ./backend
ARG TARGETOS=linux
ARG TARGETARCH=arm64
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/ernestonet ./backend

FROM --platform=$BUILDPLATFORM node:24-alpine AS frontend
WORKDIR /src
COPY pnpm-lock.yaml pnpm-workspace.yaml package.json ./
COPY artifacts ./artifacts
COPY lib ./lib
RUN corepack enable && corepack prepare pnpm@10.15.1 --activate && pnpm install --frozen-lockfile
RUN pnpm --filter @workspace/ernestonet run build

FROM scratch
COPY --from=backend /out/ernestonet /app/ernestonet
COPY --from=frontend /src/artifacts/ernestonet/dist/public /app/public
COPY backend/migrations /app/migrations
ENV ERNESTONET_DB=/var/lib/ernestonet/ernestonet.db
ENV ERNESTONET_STATIC=/app/public
EXPOSE 8080
ENTRYPOINT ["/app/ernestonet"]
