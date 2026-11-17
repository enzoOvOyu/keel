ARG BASE_IMAGE=ubuntu:26.10@sha256:c4ca31b6e93261c5dd773826f789738a49e414ca04fc094b1ccd0f91e07329a2
FROM ${BASE_IMAGE}
ARG DEBIAN_FRONTEND=noninteractive
LABEL com.keel.project="keel" com.keel.product="keel-v2" com.keel.environment="development" com.keel.purpose="flows-container-dry-run"
RUN apt-get update && apt-get install -y --no-install-recommends \
    bash ca-certificates curl wget openssl jq git rsync openssh-client \
    tar gzip unzip xz-utils file coreutils util-linux procps findutils sudo \
    python3 python3-venv python3-pip python3-yaml python3-requests python3-paramiko python3-jinja2 \
    ansible-core shellcheck yamllint \
    iproute2 iputils-ping dnsutils netcat-openbsd ethtool tcpdump iperf3 \
    pciutils usbutils lshw dmidecode numactl lsscsi nvme-cli smartmontools ipmitool \
    rdma-core ibverbs-utils infiniband-diags perftest fio stress-ng kmod \
    && dpkg-query -W -f='${Package}\t${Version}\n' > /usr/local/share/keel-package-manifest.tsv \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /work
CMD ["bash"]
