FROM python:3.12-slim-bookworm@sha256:935c3c5b12357a7e10caa9c1e6ca5692344d97cf229832ef584be2cec9fc03df AS anchor
RUN apt-get update && apt-get install -y --no-install-recommends openssh-client ca-certificates \
    && rm -rf /var/lib/apt/lists/*
# Only the SSH toolchain is in the image. Keys, Known Hosts and scripts arrive at runtime.
WORKDIR /work
CMD ["bash"]

FROM anchor AS ssh-test-target
RUN apt-get update && apt-get install -y --no-install-recommends openssh-server \
    && rm -rf /var/lib/apt/lists/* /etc/ssh/ssh_host_* \
    && useradd --create-home --shell /bin/bash keeltest \
    && passwd -d keeltest && mkdir -p /run/sshd
CMD ["/usr/sbin/sshd", "-D", "-e", "-h", "/run/ssh-fixture/host_key", "-o", "AuthorizedKeysFile=/run/ssh-fixture/authorized_keys", "-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no", "-o", "PermitRootLogin=no", "-o", "AllowUsers=keeltest"]
