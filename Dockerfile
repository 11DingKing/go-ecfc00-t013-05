# syntax=docker/dockerfile:1
# Build stage: compiles a static binary for the target platform.
FROM golang:1.26 AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/patrol ./cmd/server

# Runtime stage: scratch image carrying only the compiled binary.
FROM scratch
COPY --from=builder /out/patrol /patrol
EXPOSE 59596
ENTRYPOINT ["/patrol"]
