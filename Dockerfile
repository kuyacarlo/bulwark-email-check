# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd ./cmd
COPY internal ./internal

ARG VERSION=dev
RUN CGO_ENABLED=0 GOFLAGS=-mod=vendor GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
    go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/bwcheck ./cmd/bwcheck

FROM alpine:3
RUN mkdir -p /work
COPY --from=build /out/bwcheck /usr/local/bin/bwcheck
WORKDIR /work
ENTRYPOINT ["/usr/local/bin/bwcheck"]
