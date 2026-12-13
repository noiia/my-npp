# 1. Build the React app
FROM node:24-alpine3.22 AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# The in-app tutorial imports it (../../TUTORIAL.md from src/).
COPY TUTORIAL.md /TUTORIAL.md
RUN npm run build

# 2. Test and build the API into one static binary
FROM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
# The tests check that the tutorial's example is accepted.
COPY TUTORIAL.md /TUTORIAL.md
RUN go vet ./... && go test ./... \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /newspaper ./cmd/newspaper

# 3. Runtime: Alpine, one binary and static assets.
FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
 && adduser -D -H -u 10001 app \
 && mkdir /data && chown app /data
WORKDIR /app
COPY --from=server /newspaper ./
COPY --from=web /src/dist ./public
ENV PORT=8080 DB_PATH=/data/newspaper.db PUBLIC_DIR=/app/public
USER app
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD ["/app/newspaper", "health"]
ENTRYPOINT ["/app/newspaper"]
