FROM rust:1.100-slim-trixie AS web
RUN rustup target add wasm32-unknown-unknown
WORKDIR /src
COPY web web
RUN cd web && cargo bundle

FROM golang:1.27-trixie AS server
WORKDIR /src/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server ./
COPY --from=web /src/server/internal/site/dist internal/site/dist
ARG VERSION=docker
RUN CGO_ENABLED=1 go build -trimpath -ldflags "-s -w -linkmode external -extldflags -static -X main.version=$VERSION" -tags "sqlite_omit_load_extension netgo osusergo" -o /rokad ./cmd/rokad
RUN mkdir /data

FROM scratch
COPY --from=server /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=server --chown=10001:10001 /data /data
COPY --from=server /rokad /rokad
USER 10001:10001
ENV DATABASE_URL=/data/rokad.db
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/rokad", "health"]
ENTRYPOINT ["/rokad"]
