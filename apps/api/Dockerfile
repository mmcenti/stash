FROM node:24.19.0-bookworm-slim AS frontend
WORKDIR /src
COPY package.json package-lock.json ./
COPY apps/web/ apps/web/
COPY apps/api/package.json apps/api/package.json
RUN npm ci --no-audit --no-fund
RUN npm run build --workspace apps/web

FROM golang:1.26-bookworm AS builder
WORKDIR /src/apps/api
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
COPY --from=frontend /src/apps/web/build/ ./internal/webui/assets/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /stash ./cmd/api

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=builder /stash /app/stash
ENV PORT=8080 GOMEMLIMIT=160MiB DATABASE_URL=/data/stash.db
EXPOSE 8080
ENTRYPOINT ["/app/stash"]
CMD ["serve"]
