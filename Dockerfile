# The build stages run on the building machine; Go compiles for the target without emulation.
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG VERSION=
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/dist/ web/dist/
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/cmdsmtp ./cmd/cmdsmtp && mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/cmdsmtp /cmdsmtp
COPY --from=build --chown=65532:65532 --chmod=700 /out/data /data
VOLUME /data
# The web interface, and mail. 2587 and 2465 are for listeners that you add.
EXPOSE 8025 2525 2587 2465
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s CMD ["/cmdsmtp", "healthcheck", "--data-dir", "/data", "--ui-bind", "0.0.0.0:8025"]
ENTRYPOINT ["/cmdsmtp"]
CMD ["run", "--data-dir", "/data", "--ui-bind", "0.0.0.0:8025"]
