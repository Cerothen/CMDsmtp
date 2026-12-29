# The build stages run on the building machine; Go compiles for the target without emulation.
FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
COPY packaging/licenses.sh ../packaging/
RUN npm run build && ../packaging/licenses.sh npm > /licenses.md

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG VERSION=
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY --from=web /src/web/dist/ web/dist/
COPY --from=web /licenses.md /out/
COPY packaging/licenses.sh packaging/
RUN packaging/licenses.sh go > /out/THIRD_PARTY_LICENSES.md && cat /out/licenses.md >> /out/THIRD_PARTY_LICENSES.md
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/cmdsmtp ./cmd/cmdsmtp && mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/cmdsmtp /cmdsmtp
COPY --from=build /out/THIRD_PARTY_LICENSES.md /
COPY --from=build --chown=65532:65532 --chmod=700 /out/data /data
VOLUME /data
# The web interface, and mail.
EXPOSE 8025 25 587 465
USER 65532:65532
HEALTHCHECK --interval=30s --timeout=6s --start-period=10s CMD ["/cmdsmtp", "healthcheck", "--data-dir", "/data"]
ENTRYPOINT ["/cmdsmtp"]
CMD ["run", "--data-dir", "/data"]
