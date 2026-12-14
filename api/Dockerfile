# Multi-arch (amd64 NAS, arm64) static build.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/pravdomer-api ./cmd/pravdomer-api && mkdir /out/state

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/pravdomer-api /pravdomer-api
# A new named volume on /state inherits this ownership, so nonroot can write.
COPY --from=build --chown=65532:65532 /out/state /state
EXPOSE 8096
USER nonroot
ENTRYPOINT ["/pravdomer-api"]
