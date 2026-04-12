FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/indie ./cmd/indie && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/demo-mcp ./cmd/demo-mcp

FROM alpine:3.20
RUN addgroup -S indie && adduser -S -G indie indie
WORKDIR /app
COPY --from=build /out/indie /usr/local/bin/indie
COPY --from=build /out/demo-mcp /usr/local/bin/demo-mcp
USER indie
ENTRYPOINT ["/usr/local/bin/indie"]
