FROM golang:1.25 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=arm
ARG TARGETVARIANT=v7
# VERSION is shown in the settings (system status) so it is clear which build
# runs on a device; deploy-pi.ps1 and the Makefile pass `git describe`.
ARG VERSION=dev

RUN mkdir -p /out && \
    if [ "$TARGETARCH" = "arm" ]; then \
      export GOARM="${TARGETVARIANT#v}"; \
      CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=$GOARM \
      go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/app .; \
    else \
      CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
      go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/app .; \
    fi
