FROM node@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS packages
WORKDIR /opt
RUN npm install --ignore-scripts --no-audit --no-fund --save-exact @qoder-ai/qoder-agent-sdk@1.0.62 zod@4.1.12 && \
    node -e "require('assert').equal(require('./package-lock.json').packages['node_modules/@qoder-ai/qoder-agent-sdk'].integrity,'sha512-S0k1zotvH/6s1MgRk/lxgAxm39/16fVr660/aNszjLoNAw122c3hnoGZ4wIXZiTbUHK+Z+g+2g4ksjsOsl1JMw==')"
RUN node -e "fetch('https://download.qoder.com/qodercli/releases/1.1.111/qodercli-linux-x64.tar.gz').then(async r=>{if(!r.ok)throw Error(String(r.status)); await require('node:stream/promises').pipeline(r.body,require('fs').createWriteStream('/tmp/cli.tar.gz'))})" && \
    echo '639dd8a726beef13d1373bc76728db7c94435522f82a651293f420653f0a3777  /tmp/cli.tar.gz' | sha256sum -c - && \
    mkdir /tmp/unpack && tar xzf /tmp/cli.tar.gz -C /tmp/unpack && \
    find /tmp/unpack -type f -name qodercli -exec install -m 0555 {} /opt/qodercli \; && test -x /opt/qodercli
FROM node@sha256:115c0283a4266dd3efe6c0cd3841738842d8fd66fb8b4fd2eebbaee2ff7d27b8 AS isolated
WORKDIR /opt
COPY --from=packages /opt/ /opt/
ENV HOME=/tmp XDG_CONFIG_HOME=/tmp/config XDG_CACHE_HOME=/tmp/cache XDG_STATE_HOME=/tmp/state
USER 10001:10001
CMD ["node","--input-type=module","-"]
