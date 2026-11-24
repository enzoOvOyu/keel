FROM keel-flows-ssh-test-target:stage1
COPY mock-switch/os-release /etc/os-release
COPY stateful/switch.py /usr/local/bin/mock-state
COPY stateful/ztp-agent.py /usr/local/bin/ztp-agent
COPY stateful/start.sh /usr/local/bin/start-fabric-mock
RUN chmod +x /usr/local/bin/mock-state /usr/local/bin/ztp-agent /usr/local/bin/start-fabric-mock && for name in nv ip decode-syseeprom lldpctl mock-fault systemctl; do ln -sf /usr/local/bin/mock-state /usr/local/bin/$name; done
CMD ["/usr/local/bin/start-fabric-mock"]
