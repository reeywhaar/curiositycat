# syntax=docker/dockerfile:1
# The dev run's site, built from the checkout. Not published.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY dev/site ./dev/site
RUN CGO_ENABLED=0 go build -o /out/site ./dev/site

FROM alpine:3.22
COPY --from=build /out/site /usr/local/bin/site
EXPOSE 80
CMD ["site"]
