# Pinned Linux-AMD64 test environment for Worker MCP v0.0.2 measurement step 2.
# Base digest, npm lockfile and qodercli artifact are pinned; see qoder-pin.json.
# Build: docker build -f poc/v002/Dockerfile -t worker-poc:qoder-1062-v002 poc/v002
FROM node@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8

WORKDIR /opt

COPY package.json package-lock.json /opt/
RUN set -eu; \
    echo '80bb2415315de239d320f181b68007620f4a49cac9f105098c917a870c8b34b2  /opt/package.json' | sha256sum -c -; \
    echo '80b5f192bbd936f5614646f1416583fc09f1036b88501873437cb9c61c042ae4  /opt/package-lock.json' | sha256sum -c -; \
    npm ci --ignore-scripts --no-audit --no-fund; \
    node -e "const l=require('/opt/package-lock.json');const p=l.packages['node_modules/@qoder-ai/qoder-agent-sdk'];require('assert').equal(p.version,'1.0.62');require('assert').equal(p.integrity,'sha512-S0k1zotvH/6s1MgRk/lxgAxm39/16fVr660/aNszjLoNAw122c3hnoGZ4wIXZiTbUHK+Z+g+2g4ksjsOsl1JMw==')"

RUN set -eu; \
    node -e "fetch('https://download.qoder.com/qodercli/releases/1.1.111/qodercli-linux-x64.tar.gz').then(async r=>{if(!r.ok)throw Error(String(r.status)); await require('node:stream/promises').pipeline(r.body,require('fs').createWriteStream('/tmp/cli.tar.gz'))})"; \
    echo '639dd8a726beef13d1373bc76728db7c94435522f82a651293f420653f0a3777  /tmp/cli.tar.gz' | sha256sum -c -; \
    mkdir /tmp/unpack; \
    tar xzf /tmp/cli.tar.gz -C /tmp/unpack; \
    find /tmp/unpack -type f -name qodercli -exec install -m 0555 {} /opt/qodercli \;; \
    test -x /opt/qodercli; \
    echo 'c9c4043b73cf5d36f9afa7d425b1647913564bfc1b6ac035d42ef9f74fb045ef  /opt/qodercli' | sha256sum -c -; \
    rm -rf /tmp/unpack /tmp/cli.tar.gz

COPY qoder-pin.json settings.pinned.json cli-infer.sh probe-cli-offline.sh probe-sdk-offline.sh probe-sdk-offline.mjs /opt/v002/
RUN chmod 0555 /opt/v002/cli-infer.sh /opt/v002/probe-cli-offline.sh /opt/v002/probe-sdk-offline.sh; \
    chmod 0444 /opt/v002/qoder-pin.json /opt/v002/settings.pinned.json /opt/v002/probe-sdk-offline.mjs

ENV HOME=/tmp/qoder-home \
    XDG_CONFIG_HOME=/tmp/qoder-home/config \
    XDG_CACHE_HOME=/tmp/qoder-home/cache \
    XDG_STATE_HOME=/tmp/qoder-home/state \
    QODER_CONFIG_DIR=/tmp/qoder-config \
    QODER_WORKING_DIR=/tmp/qoder-work \
    QODER_DIAG_DIR=/tmp/qoder-diag

USER 10001:10001
CMD ["node", "--input-type=module", "-"]
