# The build context contains only the verified Linux binary and its license.
# gozel/purego requires the glibc loader even with CGO_ENABLED=0.
FROM node:24-bookworm-slim@sha256:57701ab7c5e907b8a28c043c4ae5dad66156fc2016bc05602f07d688cf2c0202
ENV TZ=Asia/Shanghai HOME=/srv/aibot/.local
WORKDIR /srv/aibot
COPY --chmod=0555 zerobot /usr/local/bin/zerobot
COPY LICENSE /usr/share/doc/aibot/LICENSE
USER node
HEALTHCHECK --interval=3s --timeout=3s --start-period=12s --retries=3 \
  CMD ["node", "-e", "fetch('http://127.0.0.1:3010/api/session').then(async r => process.exit(r.ok && (await r.json()).authenticated === false ? 0 : 1)).catch(() => process.exit(1))"]
ENTRYPOINT ["/usr/local/bin/zerobot"]
CMD ["-admin", "-admin-addr", "127.0.0.1:3010", "-c", ".local/config.json"]
