# LiteLLM's official image without its enterprise code, quay.io/petasus-ai/litellm, which the chart
# charts/litellm runs.
#
# LiteLLM is MIT, but the official image also holds the directory litellm/enterprise and the package
# litellm_enterprise. Their license lets nobody run them in production without a subscription, or give
# them to others, as a site's mirror of the catalog's images would. Nothing of theirs is on without a
# license key, and LiteLLM's own code does without them where they are missing.
#
# All other files are the official ones, unchanged (compare.sh). The last stage starts from nothing: a
# file removed in a layer would still be in the layer before it.
#
# A new version of LiteLLM: change the tag and the digest here, and the tag in charts/litellm/values.yaml.
# A tag is published once (.github/workflows/litellm.yml), so any other change here needs a new number at
# the tag's end, as in v1.115.1-oss.2.
ARG OFFICIAL=ghcr.io/berriai/litellm:v1.115.1@sha256:77a5829661ef3bcf03ba661ce9e59668ceaab6e1d1dc6dc52b14811209c43110

FROM ${OFFICIAL} AS official

# It runs on the builder's platform: it only moves the other one's files.
FROM --platform=$BUILDPLATFORM ${OFFICIAL} AS open
USER 0
COPY --from=official / /open/
# It fails where the code is not at its known places, or is still somewhere: read a new version's image
# again then.
RUN set -eu; \
    cd /open/app/.venv/lib/python3.*/site-packages; \
    grep -q 'BerriAI Enterprise license' litellm/enterprise/LICENSE.md litellm_enterprise-*.dist-info/licenses/LICENSE.md; \
    rm -r litellm/enterprise litellm_enterprise litellm_enterprise-*.dist-info; \
    test -s litellm-*.dist-info/licenses/LICENSE; \
    left=$(find /open \( -path '*/litellm/enterprise' -o -iname '*litellm[_-]enterprise*' \); \
      find /open -type f -exec grep -l 'BerriAI Enterprise license' {} + || true); \
    if [ -n "$left" ]; then echo "still there: $left"; exit 1; fi

FROM scratch
COPY --from=open /open/ /
# The official image's settings.
ENV PATH=/app/.venv/bin:/usr/local/sbin:/usr/local/bin:/usr/bin:/usr/sbin:/sbin:/bin \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt \
    LITELLM_RELEASE_TAG=v1.115.1 \
    PYTHONPATH=/app \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    HOME=/app \
    LITELLM_NON_ROOT=true \
    PRISMA_BINARY_CACHE_DIR=/opt/prisma/binaries \
    PRISMA_CLI_PATH=/opt/prisma/binaries/node_modules/.bin/prisma \
    PRISMA_CLI_QUERY_ENGINE_TYPE=binary \
    PRISMA_SKIP_POSTINSTALL_GENERATE=1 \
    PRISMA_HIDE_UPDATE_MESSAGE=1 \
    CHECKPOINT_DISABLE=1 \
    PRISMA_ENGINES_CHECKSUM_IGNORE_MISSING=1 \
    PRISMA_OFFLINE_MODE=true
WORKDIR /app
EXPOSE 3000 4000 4001
USER 65532:65532
ENTRYPOINT ["/app/docker-entrypoint.sh"]
LABEL org.opencontainers.image.title="LiteLLM without its enterprise code" \
      org.opencontainers.image.description="The official image of LiteLLM (MIT) without litellm/enterprise and litellm_enterprise, all else unchanged" \
      org.opencontainers.image.source="https://github.com/petasus-ai/kaas-app-catalog" \
      org.opencontainers.image.base.name="ghcr.io/berriai/litellm:v1.115.1"
