# sabagrant

Command-line utility to manage QEMU VMs and LXC containers on a Proxmox cluster declaratively, in the style of Vagrant.

Four subcommands — `up`, `destroy`, `status`, `ssh` — operate on a single YAML file describing every resource to manage.

## Build

```sh
go build -o sabagrant .
```

Requires Go 1.21+. No system dependency.

## Configuration

Two YAML files. Without an explicit flag, sabagrant looks for them in the following locations, in order:

**Resource config**:
1. `./sabagrant.yml`
2. `./sabagrant.yaml`
3. `~/.sabagrant.yml`
4. `~/.sabagrant.yaml`

**Credentials**:
1. `~/.sabagrant_creds.yml`
2. `~/.sabagrant_creds.yaml`

If a path is passed explicitly via `--config` or `--credentials`, it is used as-is; if it doesn't exist, sabagrant automatically tries the alternative extension (`.yml` ↔ `.yaml`) before failing. The `~/` prefix is resolved against `$HOME`.

If nothing is found, the error lists every path that was tried.

### `~/.sabagrant_creds.yml`

```yaml
url: "https://proxmox.example.com:8006/api2/json"
token_id: "user@realm!tokenname"
secret: "00000000-0000-0000-0000-000000000000"
insecure: false
```

| Field      | Type   | Required | Description                                                    |
|------------|--------|----------|----------------------------------------------------------------|
| `url`      | string | yes      | Proxmox API URL, `/api2/json` suffix included.                  |
| `token_id` | string | yes      | API token ID in the form `user@realm!tokenname`.                |
| `secret`   | string | yes      | Token secret (UUID).                                            |
| `insecure` | bool   | no       | `true` to skip TLS validation (self-signed cert).               |

The token must have sufficient privileges on the target nodes (typically `VM.Allocate`, `VM.Clone`, `VM.Config.*`, `VM.PowerMgmt`, `Datastore.AllocateSpace`).

### `sabagrant.yml`

Resources are declared under the root `vms:` key. The logical name (map key) is the local identifier and is used as `name` (QEMU) or `hostname` (LXC) on the Proxmox side.

```yaml
vms:
  web-01:
    type: qemu
    node: proxmox2
    template: TEMPLATE-debian-12
    vmid: 30101
    tags: [web, prod]
    cores: 2
    memory: 2048
    disk_size: 20G
    storage: local-lvm
    network:
      bridge: vmbr0
      mode: static
      ip: 192.168.1.10/24
      gateway: 192.168.1.1
      dns: [1.1.1.1, 8.8.8.8]
    ci_user: debian
    ssh_authorized_keys: "ssh-ed25519 AAAA... user@host"

  cache-01:
    type: lxc
    node: proxmox2
    template: debian-12-standard_12.12-1_amd64.tar.zst
    tags: [cache, prod]
    cores: 1
    memory: 512
    swap: 512
    disk_size: 4G
    storage: local-lvm
    unprivileged: true
    nested: false
    network:
      bridge: vmbr0
      mode: dhcp
    ssh_authorized_keys: "ssh-ed25519 AAAA... user@host"
```

#### Fields

| Field                 | Type     | Required               | Resource type | Description                                                                                            |
|-----------------------|----------|------------------------|---------------|--------------------------------------------------------------------------------------------------------|
| `type`                | string   | no (defaults to `qemu`) | both         | `qemu` (clone of a VM template) or `lxc` (creation from an OS `vztmpl` archive).                       |
| `node`                | string   | yes                    | both          | Target Proxmox node name (e.g. `proxmox2`).                                                            |
| `template`            | string   | yes                    | both          | QEMU: name of the VM template. LXC: filename `*.tar.{xz,zst}` or full volid `local:vztmpl/...`.        |
| `vmid`                | int      | no                     | both          | If omitted, assigned automatically via `/cluster/nextid`.                                              |
| `tags`                | []string | no                     | both          | User tags. The `sabagrant` tag is added automatically (see *Behavior*).                                |
| `cores`               | int      | no                     | both          | Number of CPU cores.                                                                                    |
| `memory`              | int      | no                     | both          | Memory in MB.                                                                                           |
| `swap`                | int      | no                     | lxc           | Swap in MB. Rejected for `qemu`.                                                                        |
| `disk_size`           | string   | qemu: no / lxc: yes    | both          | Size with `G` suffix (e.g. `20G`). QEMU: resize after clone. LXC: rootfs size at creation.             |
| `storage`             | string   | yes                    | both          | Proxmox storage for the disk/rootfs (e.g. `local-lvm`).                                                |
| `network.bridge`      | string   | yes                    | both          | Proxmox bridge (e.g. `vmbr0`).                                                                          |
| `network.mode`        | string   | yes                    | both          | `static` or `dhcp`.                                                                                     |
| `network.ip`          | string   | static mode            | both          | IP address with CIDR mask (e.g. `192.168.1.10/24`).                                                    |
| `network.gateway`     | string   | static mode            | both          | Gateway.                                                                                                |
| `network.dns`         | []string | no                     | both          | DNS servers (static mode).                                                                              |
| `ci_user`             | string   | no                     | qemu          | cloud-init user created in the VM. Rejected for `lxc` (uses `root` by default).                        |
| `ssh_authorized_keys` | string   | no                     | both          | Inline SSH public key (`ssh-... AAAA... [comment]`) OR path to a `.pub` file (`~` handled).            |
| `unprivileged`        | bool     | no                     | lxc           | `true` for an unprivileged container, `false` for privileged. If omitted, the Proxmox default applies. Rejected for `qemu`. |
| `nested`              | bool     | no                     | lxc           | `true` enables nested virtualization (sends `features=nesting=1`). Required for Docker inside the LXC. Rejected for `qemu`. |
| `provision`           | string   | no                     | qemu          | Multiline shell script run inside the VM right after creation. Rejected for `lxc` (see *Post-creation provisioning*).        |

#### Template prerequisites

- **QEMU**: the VM template must have cloud-init enabled (cloud-init drive attached) for IP/SSH injection to work. Main disk on `scsi0`.
- **LXC**: use an OS archive from `local/CT templates` (not a container converted into a template). The utility injects SSH/network directly at creation, so no preparation is required on the template side beyond choosing the OS.

## Commands

All commands accept the following global flags:

| Flag             | Default                    | Description                                                            |
|------------------|----------------------------|------------------------------------------------------------------------|
| `--config`       | discovery (see above)      | Path to the YAML describing resources. Extension fallback if missing.   |
| `--credentials`  | discovery (see above)      | Path to the authentication YAML. Extension fallback if missing.         |
| `-v, --verbose`  | `false`                    | Verbose output.                                                         |

If a `[name]` argument is passed, the command applies only to the resource with that logical name. Without an argument, it applies to **all** the resources declared in the YAML.

### `sabagrant up [name]`

Creates and starts one or all resources. Idempotent:

| Current state      | Action                                                  |
|--------------------|---------------------------------------------------------|
| Absent from cluster | Provisions (QEMU clone or LXC create) and starts.      |
| Present, stopped   | Starts only (no re-clone, no re-config).                |
| Present, running   | No-op.                                                  |
| Present, **not tagged `sabagrant`** | Refusal ("unmanaged"), non-zero exit.   |

### `sabagrant destroy [name]`

Stops and deletes one or all managed resources:

| Current state     | Action                                              |
|-------------------|-----------------------------------------------------|
| Present, running  | Stop then delete (`purge=1`).                       |
| Present, stopped  | Delete (`purge=1`).                                 |
| Absent            | "already gone", exit 0 (idempotent).                |
| **Not tagged `sabagrant`** | **Explicit refusal**, non-zero exit.       |

### `sabagrant status [name]`

Prints an aligned table with one line per resource declared in the YAML:

```
NAME      TYPE  VMID   NODE      STATUS    IP
cache-01  lxc   101    proxmox2  running   192.168.0.42
db-01     qemu  -      -         missing   -
web-01    qemu  30101  proxmox2  running   192.168.0.21
```

| STATUS      | Meaning                                                                                |
|-------------|----------------------------------------------------------------------------------------|
| `running`   | The resource exists, is managed by sabagrant (tag present) and is running.             |
| `stopped`   | Same, but stopped.                                                                     |
| `missing`   | No Proxmox resource matches the YAML (by VMID or by name).                             |
| `unmanaged` | A resource matches by VMID or by name but does not carry the `sabagrant` tag.          |

The `IP` column is populated only for `running` resources:

- **LXC**: queried from `/nodes/{node}/lxc/{vmid}/interfaces`, no agent required. All non-loopback IPv4 addresses are displayed (comma-separated).
- **QEMU**: queried from the guest agent via `/nodes/{node}/qemu/{vmid}/agent/network-get-interfaces`. **Requires `qemu-guest-agent` installed and enabled in the VM**; otherwise the column shows `-`.

### `sabagrant ssh <name> [-- <remote-command>...]`

Opens an SSH session to a sabagrant-managed resource. The system `ssh` binary is `exec`-ed (process replacement), so TTY, Ctrl+C and exit codes are native.

| Flag             | Default | Description                                                                       |
|------------------|---------|-----------------------------------------------------------------------------------|
| `-i, --identity` | —       | Path to the private key passed to `ssh -i`. Otherwise ssh uses the agent / `~/.ssh/id_*`. |
| `-p, --port`     | `22`    | SSH port.                                                                          |

The target user is:
- `ci_user` for QEMU VMs if set in the YAML,
- `root` for LXCs (and QEMU fallback when `ci_user` is not defined).

The IP is the one auto-discovered (cf. `status`); when several IPs are present, the first one is used.

Preconditions:
- resource declared in the YAML,
- present, managed (`sabagrant` tag) and `running`,
- IP resolvable (for QEMU: `qemu-guest-agent` required).

Otherwise: explicit error, non-zero exit.

The options `StrictHostKeyChecking=no` and `UserKnownHostsFile=/dev/null` are always passed (like `vagrant ssh`) to avoid fingerprint conflicts when IPs are recycled after `destroy` + `up`.

Anything after `--` is passed as a remote command to ssh (non-interactive mode):

```sh
./sabagrant ssh web-01                       # interactive session
./sabagrant ssh web-01 -- uptime             # runs uptime then exits
./sabagrant ssh web-01 -i ~/.ssh/id_ed25519  # explicit key
./sabagrant ssh web-01 -p 2222 -- whoami     # custom port + command
```

## Post-creation provisioning (QEMU only)

Once `up` has just **created** a QEMU VM, sabagrant can run a list of commands inside it via the Proxmox **qemu-guest-agent** API (`POST /agent/exec` + polling `/agent/exec-status`). No SSH access from the sabagrant host is required.

**Template prerequisite**: the `qemu-guest-agent` package must be installed and running inside the guest (and `agent = 1` on the Proxmox side, which is typical of standard cloud-init templates). sabagrant polls `agent/ping` for up to 90 s before giving up.

**Format** — `provision:` is a single multiline shell script, written as a YAML block scalar (`|`):

```yaml
vms:
  web-01:
    # ... usual fields ...
    provision: |
      apt-get update
      apt-get install -y nginx
      systemctl enable --now nginx
      echo "provisioned $(date)" > /var/log/sabagrant.log
```

The whole block is piped to `/bin/sh -e` on `stdin` via the guest agent. The `-e` flag means **any line that exits non-zero aborts the script**, so failures don't go silent. To opt out for a section, prefix with `set +e` and re-enable later with `set -e`.

**Limitations**:
- Rejected for `type: lxc` (the Proxmox API exposes no exec endpoint for LXC). Clear error at YAML parse time.
- Runs **only at first creation**. A subsequent `up` on an already-existing VM (running or stopped) does NOT re-run provisioning. To replay: `destroy` + `up`.
- Fail-fast on non-zero exit (`/bin/sh -e`); sabagrant aborts and surfaces `stdout`, `stderr` and `exitcode`. The VM is left in place for inspection.
- No live streaming: `stdout` / `stderr` are surfaced only at the end (the agent buffers them).

## Behavior

### Stateless

No local state file is maintained. Proxmox is the only source of truth. The logical-name → Proxmox-resource mapping relies on:
1. the **explicit VMID** in the YAML when present,
2. otherwise the pair **Proxmox `name` + `sabagrant` tag**.

### Management tag

Every resource created by sabagrant gets the `sabagrant` tag (in addition to user tags). This tag is the marker that authorizes destructive operations. **Do not remove this tag manually** from a still-managed resource — sabagrant would then see it as "unmanaged" and refuse `destroy`.

### Cluster cache latency

The Proxmox `/cluster/resources` endpoint is cached for ~10 s. A `status` run immediately after an `up` or a `destroy` can show stale state. Destructive operations (`destroy`) also query the real-time status via `/nodes/{n}/{type}/{vmid}/status/current` to avoid relying on the cache.

### No config re-apply

Changing a field (cores, memory, network…) in the YAML of an already-created resource has **no** effect on a subsequent `up`. To apply a new configuration, run `destroy` then `up`.

## Known limitations

- VLAN network tagging not supported.
- QEMU disk hardcoded to `scsi0` (compatible with most Linux Proxmox templates).
- No `reload` command (configuration re-application).
- No multi-cluster support; a single `url` per credentials file.
- LXC templates are looked up across every storage on the target node that supports `vztmpl`; resolution is done by full volid or exact filename (no partial match).

## Full example

The `examples/` folder contains a `credentials.yaml` and a `sabagrant.yaml` ready to be adapted. To use the default paths:

```sh
cp examples/credentials.yaml ~/.sabagrant_creds.yml
cp examples/sabagrant.yaml   ./sabagrant.yml

# With the defaults, --config / --credentials are no longer needed:
./sabagrant status
./sabagrant up web-01
./sabagrant up
./sabagrant ssh web-01
./sabagrant destroy
```

Otherwise, override explicitly:

```sh
./sabagrant status --config examples/sabagrant.yaml --credentials examples/credentials.yaml
```
