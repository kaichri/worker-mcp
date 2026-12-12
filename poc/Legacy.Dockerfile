FROM worker-poc:qoder-1062
USER root
RUN apt-get update -qq && apt-get install -y --no-install-recommends qemu-user >/dev/null
RUN printf '#!/bin/sh\nexec /usr/bin/qemu-x86_64 -cpu Nehalem /opt/qodercli "$@"\n' >/opt/legacy && chmod 0555 /opt/legacy
USER 10001:10001
