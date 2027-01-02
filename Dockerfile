# The catalog's image, quay.io/edgestack/kaas-catalog: the tool (kaas-catalog), the
# catalog's charts packaged (/catalog/charts), its stack templates (/catalog/templates) and the
# import's settings (/catalog/import-config.yaml), the apps' descriptions in the console's
# languages (/catalog/descriptions) and the level of each chart and template
# (/catalog/levels.yaml). It downloads nothing: every chart is in the
# repository, those of others vendored by hack/vendor, so a build of a commit is that commit.
#
# The Go stages run on the builder's platform and cross-compile; only the last stage is the
# target's, and it runs nothing.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY hack hack
COPY charts charts
COPY catalog catalog
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/kaas-catalog ./cmd/kaas-catalog
# Refuses a chart that holds Bitnami's (README, "Licenses").
RUN go run ./hack/package-charts charts /out/catalog/charts \
 && cp catalog/import-config.yaml catalog/levels.yaml /out/catalog/ \
 && cp -r catalog/templates catalog/descriptions /out/catalog/
# The licenses of what the program is built with, which ask to go with it.
RUN go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' ./cmd/kaas-catalog | sort -u | \
    while read -r module dir; do \
      mkdir -p "/out/licenses/go/$module" && \
      find "$dir" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \) \
        -exec cp {} "/out/licenses/go/$module/" \; && \
      [ -n "$(ls "/out/licenses/go/$module")" ] || { echo "$module has no license file"; exit 1; }; \
    done \
 && cp "$(go env GOROOT)/LICENSE" /out/licenses/go/LICENSE
COPY LICENSE NOTICE /out/licenses/

# The user nonroot (65532), which the chart's pods run as, with a read-only root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/kaas-catalog /usr/local/bin/kaas-catalog
COPY --from=build /out/catalog /catalog
COPY --from=build /out/licenses /licenses
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/kaas-catalog"]
