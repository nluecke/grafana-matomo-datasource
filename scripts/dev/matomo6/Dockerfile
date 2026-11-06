# Matomo 6 pre-release on top of the official 5.x image (same PHP/Apache setup and entrypoint).
# The release tarball is verified with the Matomo release key, as in the official image.
ARG BASE_IMAGE=matomo:5.14.2-apache
FROM ${BASE_IMAGE}
ARG MATOMO6_VERSION=6.0.0-rc1
RUN set -eux; \
    apt-get update; apt-get install -y --no-install-recommends gnupg dirmngr; \
    cd /tmp; \
    curl -fsSL -o matomo.tar.gz "https://builds.matomo.org/matomo-${MATOMO6_VERSION}.tar.gz"; \
    curl -fsSL -o matomo.tar.gz.asc "https://builds.matomo.org/matomo-${MATOMO6_VERSION}.tar.gz.asc"; \
    export GNUPGHOME="$(mktemp -d)"; \
    gpg --batch --keyserver keyserver.ubuntu.com --recv-keys F529A27008477483777FC23D63BB30D0E5D2C749; \
    gpg --batch --verify matomo.tar.gz.asc matomo.tar.gz; \
    rm -rf /usr/src/matomo; tar -xzf matomo.tar.gz -C /usr/src/; \
    chown -R www-data:www-data /usr/src/matomo; \
    rm -rf "$GNUPGHOME" matomo.tar.gz matomo.tar.gz.asc /var/lib/apt/lists/*
