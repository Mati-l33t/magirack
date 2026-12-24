FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-fund --no-audit
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS app
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/package.json web/
COPY --from=web /src/web/dist web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags='-s -w' -o /out/magirack ./cmd/magirack
RUN mkdir /out/data

FROM gcr.io/distroless/static-debian13:nonroot
LABEL org.opencontainers.image.source=https://github.com/Mati-l33t/magirack org.opencontainers.image.licenses=MIT
COPY --from=app /out/magirack /usr/local/bin/magirack
COPY --from=app --chown=nonroot:nonroot --chmod=700 /out/data /var/lib/magirack
VOLUME /var/lib/magirack
EXPOSE 8420
HEALTHCHECK --interval=1m --timeout=10s --start-period=30s CMD ["/usr/local/bin/magirack", "health"]
ENTRYPOINT ["/usr/local/bin/magirack"]
