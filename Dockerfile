# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
# The module files first, on their own layer, so a source edit does not download them again.
COPY go.mod go.sum ./
RUN go mod download
# Path by path rather than a .dockerignore: an allowlist cannot let private/ in by accident.
COPY main.go ./
COPY internal ./internal
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X curiositycat/internal/app.Version=$VERSION" -o /out/curiositycat .

FROM alpine:3.22
COPY --from=build /out/curiositycat /usr/local/bin/curiositycat
EXPOSE 80
# The binary's own subcommand, so the image needs no HTTP client and a wedged process fails it.
HEALTHCHECK --interval=30s --timeout=5s --start-period=3s CMD ["curiositycat", "healthcheck"]
ENTRYPOINT ["curiositycat"]
CMD ["serve"]
