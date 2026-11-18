FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends kea-dhcp4-server kea-ctrl-agent tftpd-hpa tftp-hpa ca-certificates && rm -rf /var/lib/apt/lists/*
RUN ln -s "$(find /usr/lib -name libdhcp_lease_cmds.so | head -1)" /usr/local/lib/kea-lease-cmds.so
COPY start.sh /usr/local/bin/keel-kea
ENTRYPOINT ["/bin/sh", "/usr/local/bin/keel-kea"]
