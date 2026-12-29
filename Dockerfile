# Build stage: compile a static binary. CGO is off because the SQLite driver
# (modernc.org/sqlite) is pure Go.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/waymark ./cmd/waymark \
 && mkdir /out/data

# Runtime stage: distroless "static" has no shell or package manager, but does
# include CA certificates (needed to fetch Cloudflare Access signing keys).
# The nonroot variant runs as UID 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/waymark /usr/local/bin/waymark
COPY --from=build --chown=65532:65532 /out/data /data
ENV WAYMARK_DB=/data/waymark.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["waymark"]
CMD ["serve"]
