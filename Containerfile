FROM --platform=$BUILDPLATFORM golang:1.25-bookworm AS builder

ENV DEBIAN_FRONTEND=noninteractive

COPY go.mod go.sum ./
RUN go mod download

COPY . /usr/src/webhook-rss
WORKDIR /usr/src/webhook-rss

ARG TARGETOS TARGETARCH
RUN GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -o /usr/bin/webhook-rss .

FROM debian:stable-slim AS final
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y ca-certificates && apt-get clean && rm -rf /var/lib/apt/lists/*

COPY --from=builder /usr/bin/webhook-rss /usr/bin/webhook-rss

CMD ["/usr/bin/webhook-rss"]
