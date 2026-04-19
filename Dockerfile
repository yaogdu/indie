ARG GO_IMAGE=golang:1.23-alpine
ARG RUNTIME_IMAGE=alpine:3.20

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/indie ./cmd/indie && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o /out/demo-mcp ./cmd/demo-mcp

FROM ${RUNTIME_IMAGE}
RUN addgroup -S indie && adduser -S -G indie indie
WORKDIR /app
COPY --from=build /out/indie /usr/local/bin/indie
COPY --from=build /out/demo-mcp /usr/local/bin/demo-mcp
USER indie
ENTRYPOINT ["/usr/local/bin/indie"]
