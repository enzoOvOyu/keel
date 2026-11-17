FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends kea-dhcp4-server kea-ctrl-agent ca-certificates && rm -rf /var/lib/apt/lists/*
COPY start.sh /usr/local/bin/keel-kea
ENTRYPOINT ["/bin/sh", "/usr/local/bin/keel-kea"]
