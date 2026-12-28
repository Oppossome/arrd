# The build stages run on the build machine's own platform: arrd is pure Go
# without cgo, so other platforms are cross-compiled instead of emulated.
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist/ web/dist/
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w" -o /out/arrd ./cmd/arrd \
    && mkdir /out/data

# Nothing is RUN here, which would need emulation for other platforms.
FROM alpine:3.24
COPY --from=build /out/arrd /usr/local/bin/arrd
# A new named volume mounted on /data starts as a copy of this, owner included.
COPY --from=build --chown=1000:1000 /out/data /data
ENV ARRD_DATA_DIR=/data ARRD_LISTEN=0.0.0.0:8484
USER 1000:1000
VOLUME /data
EXPOSE 8484
HEALTHCHECK --start-period=60s CMD wget -q -O /dev/null http://127.0.0.1:8484/api/v1/health
ENTRYPOINT ["arrd"]
