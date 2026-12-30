# LiteLLM's official image without its enterprise code, and with two changes: it follows no redirect of a
# model's server, but for the calls that changes.py names, and it has no pass-throughs. It is
# quay.io/petasus-ai/litellm, which the chart charts/litellm runs.
#
# LiteLLM is MIT, but the official image also holds the directory litellm/enterprise and the package
# litellm_enterprise. Their license lets nobody run them in production without a subscription, or give
# them to others, as a site's mirror of the catalog's images would. Nothing of theirs is on without a
# license key, and LiteLLM's own code does without them where they are missing.
#
# The changes are in changes.py, with the reasons, and in WEBSOCKETS_MAX_REDIRECTS below. All other files
# are the official ones, unchanged (compare.sh), and redirects.py and passthroughs.py test the changes. The
# last stage starts from nothing: a file removed in a layer would still be in the layer before it.
#
# A new version of LiteLLM: change the tag and the digest here, and the tag in charts/litellm/values.yaml.
# A tag is published once (.github/workflows/litellm.yml), so any other change here needs a new number at
# the tag's end, as in v1.115.1-oss.4.
ARG OFFICIAL=ghcr.io/berriai/litellm:v1.115.1@sha256:77a5829661ef3bcf03ba661ce9e59668ceaab6e1d1dc6dc52b14811209c43110

FROM ${OFFICIAL} AS open
USER 0
# It fails where the code is not at its known places, or is still somewhere: read a new version's image
# again then. Plain files alone: a read of a device in /dev may never end.
RUN set -eu; \
    cd /app/.venv/lib/python3.*/site-packages; \
    grep -q 'BerriAI Enterprise license' litellm/enterprise/LICENSE.md litellm_enterprise-*.dist-info/licenses/LICENSE.md; \
    rm -r litellm/enterprise litellm_enterprise litellm_enterprise-*.dist-info; \
    test -s litellm-*.dist-info/licenses/LICENSE; \
    left=$(find / -xdev \( -path '*/litellm/enterprise' -o -iname '*litellm[_-]enterprise*' \); \
      find / -xdev -type f -exec grep -l 'BerriAI Enterprise license' {} + || true); \
    if [ -n "$left" ]; then echo "still there: $left"; exit 1; fi
COPY changes.py /tmp/changes.py
RUN python /tmp/changes.py && rm /tmp/changes.py

FROM scratch
COPY --from=open / /
# How often the WebSocket client connects for one call: it goes to no second address.
ENV WEBSOCKETS_MAX_REDIRECTS=1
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
LABEL org.opencontainers.image.title="LiteLLM without its enterprise code and pass-throughs, which follows no redirects of models" \
      org.opencontainers.image.description="The official image of LiteLLM (MIT) without litellm/enterprise and litellm_enterprise, changed to follow no redirect of a model's server and to have no pass-throughs, all else unchanged" \
      org.opencontainers.image.source="https://github.com/petasus-ai/kaas-app-catalog" \
      org.opencontainers.image.base.name="ghcr.io/berriai/litellm:v1.115.1"
