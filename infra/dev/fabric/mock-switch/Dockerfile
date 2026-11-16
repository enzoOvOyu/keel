# Explicit non-production Cumulus command fixture; not a hardware emulator/UAT.
FROM keel-flows-ssh-test-target:stage1
COPY os-release /etc/os-release
COPY ip decode-syseeprom lldpctl /usr/local/bin/
RUN chmod +x /usr/local/bin/ip /usr/local/bin/decode-syseeprom /usr/local/bin/lldpctl
