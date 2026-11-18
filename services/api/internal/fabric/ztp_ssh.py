def establish_management(access):
    if not access:
        return None
    import grp
    import pwd

    username = access["username"]
    try:
        account = pwd.getpwnam(username)
    except KeyError:
        subprocess.run(["useradd", "-m", "-s", "/bin/bash", username], check=True)
        account = pwd.getpwnam(username)
    groups = []
    for group in ("nvset", "nvshow"):
        try:
            grp.getgrnam(group)
            groups.append(group)
        except KeyError:
            pass
    if groups:
        subprocess.run(["usermod", "-aG", ",".join(groups), username], check=True)

    # Write under the target account so files in its home never grant root writes.
    public_key = access["public_key"].strip()
    account_writer = """
import pathlib, sys
folder = pathlib.Path('.ssh')
folder.mkdir(mode=0o700, exist_ok=True)
folder.chmod(0o700)
path = folder / 'authorized_keys'
with path.open('a+', encoding='utf-8') as output:
    output.seek(0)
    lines = output.read().splitlines()
    if sys.argv[1] not in lines:
        output.write(('\\n' if lines else '') + sys.argv[1] + '\\n')
path.chmod(0o600)
"""
    subprocess.run(
        ["runuser", "-u", username, "--", "python3", "-c", account_writer, public_key],
        cwd=account.pw_dir, check=True,
    )
    subprocess.run(["ssh-keygen", "-A"], check=True)
    subprocess.run(["systemctl", "enable", "--now", "ssh"], check=True)
    for kind in ("ed25519", "ecdsa", "rsa"):
        path = pathlib.Path("/etc/ssh/ssh_host_" + kind + "_key.pub")
        if path.is_file():
            return " ".join(path.read_text().split()[:2])
    raise RuntimeError("SSH did not generate a host public key")
