export function formatCommand(command: string[]) {
  return command
    .map((value) =>
      /^[a-zA-Z0-9_./:=,@+%-]+$/.test(value)
        ? value
        : `'${value.replaceAll("'", "'\\''")}'`,
    )
    .join(" ");
}

// Navigation is derived from the current script, so edits never leave stale line offsets.
export type CommandModule =
  | "baseline"
  | "addressing"
  | "port"
  | "routing"
  | "roce"
  | "layer2"
  | "apply"
  | "other";
export function commandModules(
  script: string,
): { domain: CommandModule; lines: number[] }[] {
  const groups = new Map<CommandModule, number[]>();
  let nativeInterface: "addressing" | "port" | undefined;
  script.split("\n").forEach((line, index) => {
    const command = line.trim();
    if (!command || command.startsWith("#")) return;
    let domain: CommandModule = "other";
    if (
      /^(hostname\s|nv\s+(set|unset|show)\s+(system|service)\b)/.test(command)
    )
      domain = "baseline";
    else if (/^interface\s+mgmt0$/.test(command)) {
      domain = "addressing";
      nativeInterface = domain;
    } else if (/^interface\s+Ethernet\d/.test(command)) {
      domain = "port";
      nativeInterface = domain;
    } else if (
      /^(?:no\s+)?interface\s+mgmt0\s/.test(command) ||
      /^ip\s+address\s/.test(command)
    )
      domain = "addressing";
    else if (
      /^interface\s+ib\s/.test(command) ||
      /^(?:no\s+)?shutdown$/.test(command)
    )
      domain = "port";
    else if (command === "exit" && nativeInterface) {
      domain = nativeInterface;
      nativeInterface = undefined;
    } else if (/^nv\s+(set|unset|show)\s+qos\b/.test(command)) domain = "roce";
    else if (/^nv\s+config\s+(apply|save)\b/.test(command)) domain = "apply";
    else if (/^nv\s+(set|unset|show)\s+(vrf|router)\b/.test(command))
      domain = "routing";
    else if (
      /^nv\s+(set|unset|show)\s+(bridge|evpn|mlag|vlan)\b/.test(command) ||
      /^nv\s+(set|unset|show)\s+interface\s+\S+\s+(bridge|bond)\b/.test(command)
    )
      domain = "layer2";
    else if (
      /^nv\s+(set|unset|show)\s+interface\s+\S+\s+(ipv4|ipv6|ip)\b/.test(
        command,
      ) ||
      /^nv\s+set\s+interface\s+\S+\s+type\s+loopback\b/.test(command)
    )
      domain = "addressing";
    else if (/^nv\s+(set|unset|show)\s+interface\b/.test(command))
      domain = "port";
    const lines = groups.get(domain);
    if (lines) lines.push(index + 1);
    else groups.set(domain, [index + 1]);
  });
  const order: CommandModule[] = [
    "baseline",
    "addressing",
    "port",
    "layer2",
    "routing",
    "roce",
    "other",
    "apply",
  ];
  return order
    .filter((domain) => groups.has(domain))
    .map((domain) => ({ domain, lines: groups.get(domain)! }));
}
