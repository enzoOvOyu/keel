def implementation_action(step, apply):
    kind, args = step["kind"], step["arguments"]
    # keel:scope os apt_packages
    if kind == "apt_packages":
        return approved_packages(json.loads(args[0]), apply)
    # keel:scope os kernel
    if kind == "kernel":
        running = platform.release()
        desired = args[0]
        if not Path("/boot/vmlinuz-" + desired).is_file():
            return {
                "status": "unavailable" if apply else "drift",
                "readback": "Kernel image missing: " + desired,
            }
        cfg = read("/boot/grub/grub.cfg")
        linuxid = re.search(
            r"^[ \t]*menuentry .*?'(gnulinux-"
            + re.escape(desired)
            + r"-advanced-[^']+)'",
            cfg,
            re.M,
        )
        menuid = re.search(r"^[ \t]*submenu .*?'(gnulinux-advanced-[^']+)'", cfg, re.M)
        if not (linuxid and menuid):
            raise ValueError(
                "Boot loader has no verified entry for selected kernel: " + desired
            )
        entry = menuid[1] + ">" + linuxid[1]
        config = Path("/etc/default/grub.d/99-keel-kernel.cfg")
        body = "GRUB_DEFAULT=" + shlex.quote(entry) + "\n"
        saved = config.is_file() and config.read_text() == body
        if saved and running == desired:
            return action_result(True, running)
        if apply:
            if not saved:
                atomic_config(config, body)
                execute_argv(["update-grub"], 120)
            if running != desired:
                execute_argv(["grub-reboot", entry])
                return {
                    "status": "reboot_required",
                    "readback": "Next boot: " + desired,
                }
            return action_result(True, running)
        return action_result(False, running)
    # keel:scope os,post module
    if kind == "module":
        name = args[0]
        file = "/etc/modules-load.d/80-keel-" + name + ".conf"
        return policy_file(
            file,
            name + "\n",
            ["modprobe", name],
            lambda: (name, Path("/sys/module", name.replace("-", "_")).is_dir()),
            apply,
        )
    # keel:scope post startup_script
    if kind == "startup_script":
        return startup_action(args[0], args[1], apply)
    # keel:scope os driver_module
    if kind == "driver_module":
        module, error = probe(["modinfo", "-k", args[0], "-F", "filename", "nvidia"])
        return action_result(not error and bool(module), error or module)
    # keel:scope os gpu_inventory
    if kind == "gpu_inventory":
        inventory, error = probe(step["readback"])
        return action_result(not error and any(row.startswith("GPU-") for row in inventory.splitlines()), error or inventory)
    # keel:scope disk volume
    if kind == "volume":
        return volume_action(json.loads(args[0]), apply)
    # keel:scope network host_network_batch
    if kind == "host_network_batch":
        if apply and len(args) > 1:
            for link in json.loads(args[1]):
                check_peer(link, physical_interface(link.get("permanent_mac")))
        return apply_network_group(json.loads(args[0]), apply, step.get("network_trial"), args[2] if len(args) > 2 else "")
    # keel:scope post sysctl
    if kind == "sysctl":
        key, val = args
        return policy_file(
            "/etc/sysctl.d/80-keel-" + key + ".conf",
            key + " = " + val + "\n",
            ["sysctl", "-w", key + "=" + val],
            lambda: (x := execute_argv(["sysctl", "-n", key]), x == val),
            apply,
        )
    # keel:scope post ntp dns
    if kind in ("ntp", "dns"):
        if kind == "dns":
            unit = "systemd-resolved"
            path = "/etc/systemd/resolved.conf.d/80-keel.conf"
            body = "[Resolve]\nDNS=" + " ".join(args) + "\n"

            def observe():
                out, err = probe(["resolvectl", "dns"])
                global_servers = next(
                    (
                        line.partition(":")[2].split()
                        for line in (out or "").splitlines()
                        if line.startswith("Global:")
                    ),
                    [],
                )
                return out, not err and set(args) <= set(global_servers)
        else:
            unit = "systemd-timesyncd"
            path = "/etc/systemd/timesyncd.conf.d/80-keel.conf"
            body = "[Time]\nNTP=" + " ".join(args) + "\n"

            def observe():
                out, err = probe(
                    [
                        "timedatectl",
                        "show-timesync",
                        "-p",
                        "SystemNTPServers",
                        "--value",
                    ]
                )
                return out, not err and set(args) <= set((out or "").split())

        if (
            execute_argv(["systemctl", "show", unit, "-p", "LoadState", "--value"])
            != "loaded"
        ):
            raise ValueError("Project host lacks selected service: " + unit)
        return policy_file(path, body, ["systemctl", "restart", unit], observe, apply)
    # keel:scope post service
    if kind == "service":
        name, cmd, boot, *checks = args
        expected = {
            "ActiveState=" + ("active" if cmd == "start" else "inactive"),
            "UnitFileState=" + ("enabled" if boot == "enable" else "disabled"),
        }
        actual = execute_argv(step["readback"])
        if apply and not expected.issubset(actual.splitlines()):
            execute_argv(["systemctl", boot, name])
            execute_argv(["systemctl", cmd, name])
            actual = execute_argv(step["readback"])
        aligned = expected.issubset(actual.splitlines())
        if aligned and checks:
            tool = {"dcgm": ["dcgmi", "discovery", "-l"], "containerd": ["ctr", "version"]}[checks[0]]
            output, error = probe(tool)
            if checks[0] == "containerd":
                aligned = not error and "Server:" in output
            else:
                aligned = not error and bool(re.search(r"[1-9][0-9]*\s+GPUs?\s+found", output, re.I))
            actual += "\n" + (error or output)
        return action_result(aligned, actual)
    # keel:scope os runtime_version
    if kind == "runtime_version":
        name, goal = args
        actual = collect_versions()[0].get(name, "")
        if ".." in goal:
            lo, hi = goal.split("..", 1)

            def ver(s):
                if not re.fullmatch(r"[0-9]+(\.[0-9]+){0,7}", s):
                    return ()
                seq = tuple(int(x) for x in s.split("."))
                return seq + (0,) * (8 - len(seq))

            match = (
                bool(ver(actual))
                and (not lo or ver(lo) <= ver(actual))
                and (not hi or ver(actual) <= ver(hi))
            )
        else:
            match = goal == actual
        return action_result(match, actual)
    # keel:scope network rdma_binding
    if kind == "rdma_binding":
        return verify_rdma_binding(json.loads(args[0]))
    # keel:scope network host_roce_version host_roce
    if kind in ("host_roce_version", "host_roce"):
        return persistent_roce(dict(kind=kind, name=args[0], value=args[1]), apply)
    # keel:scope * driver_package software_package timezone service_state host_network
    if kind in {
        "driver_package",
        "software_package",
        "timezone",
        "service_state",
        "host_network",
    }:
        item = dict(kind=kind, name=args[0], value=args[1])
        identity = read("/sys/class/dmi/id/product_serial")
        row = alignment_settings(
            dict(
                mode="apply" if apply else "preview",
                serial=identity,
                settings=[item],
                apply=[item] if apply else [],
            ),
            identity,
        )[0]
        if row["status"] not in ("drift", "aligned"):
            raise ValueError(row.get("detail") or str(row["status"]))
        return {"status": row["status"], "readback": row["after"]}
    # keel:scope *
    raise ValueError("Unsupported implementation operation: " + kind)

# keel:scope *
