# The build context contains only the verified Linux binary and its license.
FROM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f
ENV TZ=Asia/Shanghai HOME=/srv/aibot/.local
WORKDIR /srv/aibot
COPY --chmod=0555 zerobot /usr/local/bin/zerobot
COPY LICENSE /usr/share/doc/aibot/LICENSE
USER node
HEALTHCHECK --interval=3s --timeout=3s --start-period=12s --retries=3 \
  CMD wget -q -T 2 -O - http://127.0.0.1:3010/api/session | grep -q '"authenticated":false' || exit 1
ENTRYPOINT ["/usr/local/bin/zerobot"]
CMD ["-admin", "-admin-addr", "127.0.0.1:3010", "-c", ".local/config.json"]
