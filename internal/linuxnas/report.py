#!/usr/bin/python3 -I
"""Prints the state of this server for MagiRack, one line of JSON every two seconds.

It only reads. MagiRack starts it over SSH with a key that cannot do anything
else. The only input it knows is one line such as {"log": "web"}. Then it prints
what this Docker container writes instead, until MagiRack hangs up.
"""

import collections
import glob
import http.client
import json
import os
import re
import socket
import subprocess
import sys
import threading
import time

INTERVAL = 2
LISTS = 10
SERVICES = 300
# Lines of the system log to begin with. They can be from before a restart.
LOG_START = 1000
LOG_LINE = 1000
# Lines of one report, so that it never gets too long to be read.
LOG_PART = 500
# Problems, by the numbers of syslog. They are sent at once, because a server
# that is about to freeze may not get to its next report.
URGENT = 4
# Containers can write longer lines than the system.
CONTAINER_LINE = 4000
# As often as OpenMediaVault itself, so that disks which want to sleep can.
DISK_HEALTH = 1800

# Goes up when MagiRack needs something new from this program.
PROGRAM = 6
DOCKER = "/var/run/docker.sock"
# How often in a row Docker may fail to answer before its containers count as unknown.
DOCKER_PATIENCE = 3
IMAGE_LABELS = (
    "org.opencontainers.image.version", "org.opencontainers.image.ref.name", "org.opencontainers.image.source",
    "org.label-schema.version",
)
CGROUPS = "/sys/fs/cgroup/system.slice/docker-%s.scope", "/sys/fs/cgroup/docker/%s"
LIBVIRT = "qemu:///system", "lxc:///system"
PROCESSOR_SENSORS = "coretemp", "k10temp", "zenpower", "cpu_thermal"
VM_STATES = {"1": "running", "2": "running", "3": "paused", "4": "stopping", "6": "crashed", "7": "paused"}
# Counters of sectors that a disk could not read or had to replace.
BAD_SECTORS = 5, 197, 198

# Without OpenMediaVault, nobody tells what the server is for. These are shown
# when they are installed. A service can be started by any of its units.
KNOWN_SERVICES = (
    ("SMB/CIFS", "smbd.service"),
    ("NFS", "nfs-server.service"),
    ("SSH", "ssh.service", "ssh.socket"),
    ("FTP", "vsftpd.service", "proftpd.service"),
    ("Rsync server", "rsync.service"),
    ("iSCSI", "rtslib-fb-targetctl.service", "tgt.service"),
    ("Docker", "docker.service", "docker.socket"),
    ("Virtual machines", "libvirtd.service", "libvirtd.socket", "virtqemud.service", "virtqemud.socket"),
    ("RAID monitor", "mdmonitor.service"),
    ("ZFS events", "zfs-zed.service"),
    ("MiniDLNA", "minidlna.service"),
    ("Plex", "plexmediaserver.service"),
    ("Jellyfin", "jellyfin.service"),
    ("Syncthing", "syncthing.service"),
    ("Tailscale", "tailscaled.service"),
    ("Cockpit", "cockpit.socket", "cockpit.service"),
    ("Webmin", "webmin.service"),
)
STARTS = "enabled", "enabled-runtime", "generated"
RUNS = "active", "activating", "reloading"
# Lists of packages that are older say nothing about updates.
FRESH_LISTS = 7 * 86400
PACKAGES = "/var/lib/dpkg/status", "/var/lib/apt/lists", "/var/lib/apt/lists/partial"
# Places that belong to the system or to other programs.
OTHER_PLACES = "/boot", "/efi", "/snap", "/run", "/var/lib/docker", "/var/lib/containerd", "/var/lib/containers", "/var/snap"
OTHER_FILE_SYSTEMS = "squashfs", "iso9660", "udf"


def read(path, default=""):
    try:
        with open(path, encoding="utf-8", errors="replace") as file:
            return file.read().strip()
    except OSError:
        return default


def number(text, default=0):
    try:
        return int(text)
    except ValueError:
        return default


def plain(value):
    """Reads a field of the log. Text with special characters comes as numbers, and a repeated field as a list."""
    if isinstance(value, list):
        if value and isinstance(value[0], int):
            return bytes(part for part in value if isinstance(part, int) and 0 <= part < 256).decode("utf-8", "replace")
        value = value[0] if value else ""
    return value if isinstance(value, str) else ""


def run(*command):
    environment = {"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C.UTF-8"}
    return subprocess.run(
        command, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
        env=environment, timeout=60, check=False, encoding="utf-8", errors="replace",
    ).stdout


class Log:
    """Follows the system log."""

    FIELDS = "--output-fields=MESSAGE,PRIORITY,SYSLOG_IDENTIFIER,_COMM"

    def __init__(self):
        self.lines = collections.deque(maxlen=3 * LOG_START)
        self.urgent = threading.Event()
        self.cursor = None
        self.process = None

    def start(self):
        try:
            for line in self.read("--lines=%d" % LOG_START):
                self.add(line)
        except Exception:
            pass
        self.urgent.clear()
        threading.Thread(target=self.follow, daemon=True).start()

    def read(self, *options):
        environment = {"PATH": "/usr/bin:/bin", "LC_ALL": "C.UTF-8"}
        self.process = subprocess.Popen(
            ["journalctl", "--quiet", "--output=json", self.FIELDS, *options],
            stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
            env=environment, encoding="utf-8", errors="replace",
        )
        return self.process.stdout

    def follow(self):
        while True:
            try:
                position = ["--after-cursor=" + self.cursor] if self.cursor else ["--lines=0"]
                for line in self.read("--follow", "--no-tail", *position):
                    self.add(line)
            except Exception:
                pass
            time.sleep(10)

    def add(self, line):
        entry = json.loads(line)
        self.cursor = entry["__CURSOR"]
        text = plain(entry.get("MESSAGE"))
        # Every program can write what it wants here.
        level = min(max(number(plain(entry.get("PRIORITY")), 6), 0), 7)
        source = plain(entry.get("SYSLOG_IDENTIFIER")) or plain(entry.get("_COMM"))
        self.lines.append({
            "time": int(entry["__REALTIME_TIMESTAMP"]), "level": level, "source": source[:80], "text": text[:LOG_LINE],
        })
        if level < URGENT or source in ("kernel", "systemd-logind") and level <= URGENT + 1:
            self.urgent.set()

    def take(self):
        self.urgent.clear()
        return [self.lines.popleft() for _ in range(min(LOG_PART, len(self.lines)))]

    def stop(self):
        if self.process:
            self.process.kill()


# Written by systemd, for example "lxc".
CONTAINER = bool(read("/run/systemd/container"))
PROXMOX_VOLUME = re.compile(r"/subvol-\d+-disk-\d+$")


def installed(program):
    return any(os.path.exists(folder + program) for folder in ("/usr/sbin/", "/usr/bin/", "/sbin/", "/bin/"))


class Meter:
    """Turns counters into values per second."""

    def __init__(self):
        self.last = {}

    def rate(self, key, value):
        now = time.monotonic()
        if len(self.last) > 2000:
            self.last.clear()
        then, before = self.last.get(key, (now, value))
        self.last[key] = (now, value)
        return (value - before) / (now - then) if now > then and value >= before else None


meter = Meter()


def processor():
    values = [int(value) for value in read("/proc/stat").split("\n", 1)[0].split()[1:9]]
    total = meter.rate("cpu total", sum(values))
    idle = meter.rate("cpu idle", values[3] + values[4])
    # The counters of a container do not always fit together.
    return min(max(1 - idle / total, 0), 1) if total and idle is not None else None


def processor_temperature():
    for path in glob.glob("/sys/class/hwmon/hwmon*"):
        if read(path + "/name") in PROCESSOR_SENSORS:
            value = number(read(path + "/temp1_input"))
            if value:
                return value / 1000
    return None


def memory():
    values = dict(line.split(":", 1) for line in read("/proc/meminfo").splitlines())
    size = lambda name: int(values[name].split()[0]) * 1024
    return size("MemTotal") - size("MemAvailable"), size("MemTotal")


def is_network_card(path):
    if os.path.exists(path + "/device"):
        return True
    # The card of a container is one end of a cable to its host. Those of Docker are plugged into a bridge.
    other_end = read(path + "/iflink", "0")
    return CONTAINER and other_end not in ("0", read(path + "/ifindex")) and not os.path.exists(path + "/master")


def traffic(counter):
    """Adds up the network cards, without bridges and other virtual ones."""
    cards = filter(is_network_card, glob.glob("/sys/class/net/*"))
    return meter.rate(counter, sum(number(read(card + "/statistics/" + counter)) for card in cards))


def disk_activity():
    """Returns the share of time that each disk was busy."""
    busy = {}
    for line in read("/proc/diskstats").splitlines():
        fields = line.split()
        rate = meter.rate("disk " + fields[2], int(fields[12]))
        if rate is not None:
            busy[fields[2]] = min(1, rate / 1000)
    return busy


def block_devices():
    columns = "KNAME,TYPE,SIZE,ROTA,TRAN,MODEL,SERIAL,FSTYPE,UUID,LABEL"
    return json.loads(run("lsblk", "-J", "-b", "-o", columns)).get("blockdevices", [])


def identity(device):
    """Names a file system the same way on every disk that holds a part of it."""
    if device["fstype"] == "btrfs":
        return device["uuid"]
    if device["fstype"] == "zfs_member":
        return device["label"]
    return device["kname"]


def below(device):
    yield device
    for child in device.get("children", []):
        yield from below(child)


def physical_disks(devices):
    disks = []
    if CONTAINER:
        # It sees the disks of its host, but cannot ask them anything.
        return disks
    for device in devices:
        name = device["kname"]
        # Memory cards have small parts for starting, which look like disks of their own.
        real = name[:3] not in ("zra", "nbd", "ram", "drb", "rbd") and not re.search(r"^mmcblk\d+(boot|rpmb)", name)
        if device["type"] == "disk" and number(device["size"]) and real:
            spinning = device["rota"] in (True, "1")
            disks.append({
                "name": name,
                "model": (device["model"] or "").strip(),
                "serial": device["serial"] or "",
                "size": number(device["size"]),
                "kind": "nvme" if name.startswith("nvme") else "hdd" if spinning else "ssd",
                "holds": sorted({identity(part) for part in below(device) if identity(part)}),
            })
    return disks


def zfs_pools():
    """The size of a pool that cannot be opened is a dash."""
    if not installed("zpool"):
        return []
    lines = run("zpool", "list", "-Hpo", "name,size,health").splitlines()
    return [line.split("\t") for line in lines]


def inside(path, places):
    return any(path == place or path.startswith(place + "/") for place in places)


def holds_files(path, kind):
    """Tells whether the owner keeps files there."""
    if path == "/":
        return True
    if OPENMEDIAVAULT:
        return path.startswith("/srv/")
    return kind not in OTHER_FILE_SYSTEMS and not inside(path, OTHER_PLACES)


def file_systems(devices):
    known = {part["kname"]: part for device in devices for part in below(device)}
    found = {}
    for line in read("/proc/self/mounts").splitlines():
        source, path, kind = line.split()[:3]
        # Only spaces and a few other signs are written as numbers, for example "\040".
        path = re.sub(r"\\([0-7]{3})", lambda sign: chr(int(sign[1], 8)), path)
        if not holds_files(path, kind):
            continue
        if kind == "fuse.mergerfs":
            key, label = path, os.path.basename(path) if OPENMEDIAVAULT else path
        elif source.startswith("/dev/"):
            part = known.get(os.path.basename(os.path.realpath(source)))
            if not OPENMEDIAVAULT:
                # A container cannot see the disk below its file system.
                key, label = identity(part) if part else source, path
            elif part:
                # OpenMediaVault chooses the places by itself, so they are no good names.
                key, label = identity(part), part["label"] or part["kname"]
            else:
                continue
        elif CONTAINER and kind == "zfs" and (path == "/" or PROXMOX_VOLUME.search(source)):
            # Other folders of the host would count the free space of their pool again.
            key, label = source, path
        else:
            continue
        if key in found:
            continue
        try:
            usage = os.statvfs(path)
        except OSError:
            # A broken disk must not hide the others.
            continue
        used = (usage.f_blocks - usage.f_bfree) * usage.f_frsize
        found[key] = {
            "id": key,
            "name": "System" if path == "/" else label,
            "type": kind.replace("fuse.", ""),
            "used": used,
            "size": used + usage.f_bavail * usage.f_frsize,
        }
    if installed("zfs"):
        for line in run("zfs", "list", "-Hpd", "0", "-o", "name,used,avail").splitlines():
            name, used, free = line.split("\t")
            found[name] = {"id": name, "name": name, "type": "zfs", "used": int(used), "size": int(used) + int(free)}
    return list(found.values())


def software_raid():
    arrays = []
    for path in sorted(glob.glob("/sys/block/md*/md")):
        name = path.split("/")[3]
        done, _, total = read(path + "/sync_completed").partition(" / ")
        arrays.append({
            "name": name,
            "level": read(path + "/level"),
            "state": read(path + "/array_state"),
            "size": number(read("/sys/block/%s/size" % name)) * 512,
            "missing": number(read(path + "/degraded")),
            "action": read(path + "/sync_action", "idle"),
            "progress": int(done) / int(total) if total else None,
            "members": [
                {"name": os.path.basename(member)[4:], "failed": "faulty" in read(member + "/state")}
                for member in sorted(glob.glob(path + "/dev-*"))
            ],
        })
    return arrays


def btrfs_raid():
    arrays = []
    for path in glob.glob("/sys/fs/btrfs/*-*"):
        devices = glob.glob(path + "/devinfo/*")
        if len(devices) < 2:
            continue
        levels = [os.path.basename(level) for level in glob.glob(path + "/allocation/data/*") if os.path.isdir(level)]
        members = sorted(os.listdir(path + "/devices"))
        arrays.append({
            "name": read(path + "/label") or os.path.basename(path)[:8],
            "level": "btrfs " + " ".join(sorted(levels)),
            "state": "active",
            "size": sum(number(read("%s/devices/%s/size" % (path, member))) for member in members) * 512,
            "missing": sum(read(device + "/missing") == "1" for device in devices),
            "action": "idle",
            "progress": None,
            "members": [{"name": member, "failed": False} for member in members],
        })
    return arrays


def arrays():
    pools = [{
        "name": name, "level": "zfs", "state": health.lower(), "size": number(size),
        "missing": 0, "action": "idle", "progress": None, "members": [],
    } for name, size, health in zfs_pools()]
    # A container sees the arrays of its host.
    return pools if CONTAINER else software_raid() + btrfs_raid() + pools


def disk_health(name):
    """Asks a disk how it is, but never wakes it up."""
    answer = json.loads(run("smartctl", "-n", "standby", "-j", "-i", "-H", "-A", "/dev/" + name))
    messages = " ".join(message["string"] for message in answer["smartctl"].get("messages", []))
    if "STANDBY" in messages or "SLEEP" in messages:
        return {"asleep": True}
    attributes = {entry["id"]: entry["raw"]["value"] for entry in answer.get("ata_smart_attributes", {}).get("table", [])}
    used = answer.get("nvme_smart_health_information_log", {}).get("percentage_used")
    if used is None:
        used = answer.get("endurance_used", {}).get("current_percent")
    return {
        "passed": answer.get("smart_status", {}).get("passed"),
        "temperature": answer.get("temperature", {}).get("current"),
        "badSectors": sum(attributes.get(entry, 0) for entry in BAD_SECTORS) + answer.get("scsi_grown_defect_list", 0),
        "hours": answer.get("power_on_time", {}).get("hours"),
        "lifeLeft": max(0, 100 - used) / 100 if used is not None else None,
    }


class Docker(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(10)
        self.sock.connect(DOCKER)


def docker(path):
    connection = Docker("localhost")
    try:
        connection.request("GET", path)
        return json.loads(connection.getresponse().read())
    finally:
        connection.close()


def docker_images():
    """What each image tells about its version, by the ID of the image."""
    try:
        architecture = docker("/version").get("Arch", "")
        return {entry["Id"]: {
            "architecture": architecture,
            "digests": [name.split("@")[1] for name in entry.get("RepoDigests") or [] if "@" in name],
            "created": entry.get("Created") or 0,
            "labels": {key: value for key, value in (entry.get("Labels") or {}).items() if key in IMAGE_LABELS},
        } for entry in docker("/images/json")}
    except Exception:
        return {}


def image_name(entry):
    if not entry["Image"].startswith("sha256:"):
        return entry["Image"]
    # Docker writes the ID here as soon as a newer image has taken over the name.
    try:
        return docker("/containers/%s/json" % entry["Id"])["Config"]["Image"]
    except Exception:
        return entry["Image"]


def container_name(entry):
    # A container that is being removed can have no name.
    return (entry.get("Names") or [entry["Id"][:12]])[0].lstrip("/")


def docker_containers():
    if not os.path.exists(DOCKER):
        return []
    images = docker_images()
    return [{
        "id": entry["Id"],
        "name": container_name(entry),
        "image": image_name(entry),
        "build": images.get(entry.get("ImageID")),
        "project": (entry.get("Labels") or {}).get("com.docker.compose.project", ""),
        "state": entry["State"],
        "status": entry["Status"],
        "ports": sorted({
            port["PublicPort"] for port in entry.get("Ports") or []
            if port.get("PublicPort") and port["Type"] == "tcp" and port.get("IP") not in ("127.0.0.1", "::1")
        }),
    } for entry in docker("/containers/json?all=1")]


def container_load(identifier):
    for pattern in CGROUPS:
        path = pattern % identifier
        used = number(read(path + "/memory.current"))
        if used:
            seconds = dict(line.split() for line in read(path + "/cpu.stat").splitlines())
            cache = dict(line.split() for line in read(path + "/memory.stat").splitlines())
            # The files are gone as soon as the container stops.
            rate = meter.rate("container " + identifier, number(seconds.get("usage_usec", "0")))
            return {
                "cpu": rate / 1e6 / os.cpu_count() if rate is not None else None,
                "memory": max(0, used - int(cache.get("inactive_file", 0))),
            }
    return {}


def log_pieces(answer, terminal):
    """The parts of a log as Docker sends them, with a number for the output that they are from."""
    if terminal:
        while piece := answer.readline(1 << 16):
            yield 0, piece
        return
    while len(head := answer.read(8)) == 8:
        yield head[0], answer.read(int.from_bytes(head[4:], "big"))


def log_lines(pieces):
    """Yields the time and the text of each line. Docker cuts very long ones into pieces."""
    begun = {}
    for output, piece in pieces:
        written, _, text = piece.decode("utf-8", "replace").partition(" ")
        started, before = begun.pop(output, (written, ""))
        line = (before + text)[:CONTAINER_LINE + 1]
        if piece.endswith(b"\n"):
            yield started, line.rstrip("\r\n")
        else:
            begun[output] = started, line


def hang_up():
    while os.read(0, 4096):
        pass
    os._exit(0)


def send_container_log(name):
    """Prints the latest lines of a container and every new one."""
    # Without this, the program would stay until the container writes something.
    threading.Thread(target=hang_up, daemon=True).start()
    found = [entry["Id"] for entry in docker("/containers/json?all=1") if container_name(entry) == name]
    if not found:
        return
    terminal = docker("/containers/%s/json" % found[0])["Config"]["Tty"]
    connection = Docker("localhost")
    connection.request("GET", "/containers/%s/logs?follow=1&stdout=1&stderr=1&timestamps=1&tail=%d" % (found[0], LOG_START))
    wire = connection.sock
    answer = connection.getresponse()
    if answer.status != 200:
        print(json.dumps({"error": json.loads(answer.read()).get("message", "")}), flush=True)
        return
    # It can take days until the next line.
    wire.settimeout(None)
    for written, text in log_lines(log_pieces(answer, terminal)):
        print(json.dumps({"time": written, "text": text}), flush=True)


def virtual_machines():
    machines = []
    if not installed("virsh"):
        return machines
    for driver in LIBVIRT:
        for block in run("virsh", "-r", "-c", driver, "domstats").split("Domain: ")[1:]:
            title, *lines = block.strip().splitlines()
            values = dict(line.strip().split("=", 1) for line in lines if "=" in line)
            cores = number(values.get("vcpu.current", "1"), 1)
            state = VM_STATES.get(values.get("state.state"), "stopped")
            rate = meter.rate("vm " + title, int(values["cpu.time"])) if "cpu.time" in values else None
            running = state == "running"
            machines.append({
                "name": title.strip("'"),
                "kind": "lxc" if driver.startswith("lxc") else "vm",
                "state": state,
                "cores": cores,
                "cpu": min(1, rate / 1e9 / cores) if running and rate is not None else None,
                "memory": number(values.get("balloon.rss", "0")) * 1024 if running else 0,
                "memoryTotal": number(values.get("balloon.maximum", "0")) * 1024,
            })
    return machines


OPENMEDIAVAULT = installed("omv-rpc")


def rpc(service, method):
    return json.loads(run("omv-rpc", service, method))


state = {"disks": []}
health = {}
packages = {}
docker_failures = 0


def refresh_storage():
    devices = block_devices()
    state["disks"] = physical_disks(devices)
    state["fileSystems"] = file_systems(devices)
    state["arrays"] = arrays()


def docker_enabled():
    return "enabled" in run("systemctl", "is-enabled", "docker.service", "docker.socket").split()


def refresh_containers():
    global docker_failures
    try:
        state["containers"] = docker_containers()
        docker_failures = 0
    except Exception:
        docker_failures += 1
        if docker_failures >= DOCKER_PATIENCE:
            # The last list would look as if everything still runs.
            state["containers"] = []
    state["dockerSilent"] = docker_failures >= DOCKER_PATIENCE and docker_enabled()


def refresh_machines():
    state["machines"] = virtual_machines()


def refresh_openmediavault():
    information = rpc("System", "getInformation")
    state["system"] = "OpenMediaVault"
    state["version"] = information.get("version", "")
    state["updates"] = information.get("availablePkgUpdates")
    state["restart"] = bool(information.get("rebootRequired"))
    state["services"] = [
        {"name": entry["title"], "enabled": bool(entry["enabled"]), "running": bool(entry["running"])}
        for entry in rpc("Services", "getStatus")["data"]
    ]


def distribution():
    """The name and version of the system, for example "Debian" and "13.2"."""
    lines = [line.partition("=") for line in read("/etc/os-release").splitlines()]
    values = {key: value.strip("\"'") for key, _, value in lines}
    name = values.get("NAME", "Linux").replace("GNU/Linux", "").strip()
    version = values.get("VERSION_ID", "")
    if values.get("ID") == "debian":
        # The other file only has the first number. Before a release it is "forky/sid".
        exact = read("/etc/debian_version")
        version = exact if exact[:1].isdigit() else values.get("VERSION_CODENAME", version)
    elif values.get("ID") == "ubuntu":
        # "24.04.3 LTS (Noble Numbat)"
        version = values.get("VERSION", version).partition(" (")[0]
    return name, version


def changed(path):
    try:
        return os.stat(path).st_mtime
    except OSError:
        return 0


def available_updates():
    """Counts the packages that "apt upgrade" would replace, without changing anything.

    Only the system itself downloads the lists of packages. When it no longer
    does, the answer is unknown.
    """
    stamps = [changed(path) for path in PACKAGES]
    if time.time() - max(stamps[1:]) > FRESH_LISTS:
        return None
    if packages.get("stamps") != stamps:
        # Without these files, apt keeps its cache in memory.
        memory_only = "-o", "Dir::Cache::pkgcache=", "-o", "Dir::Cache::srcpkgcache="
        answer = run("apt-get", "--simulate", "--with-new-pkgs", "-o", "Debug::NoLocking=1", *memory_only, "upgrade")
        # A summary is only there when apt has understood its lists.
        known = re.search(r"^\d+ upgraded, ", answer, re.MULTILINE)
        packages["count"] = len(re.findall(r"^Inst \S+ \[", answer, re.MULTILINE)) if known else None
        packages["stamps"] = stamps
    return packages["count"]


def restart_needed():
    if os.path.exists("/run/reboot-required"):
        return True
    # Debian only moves this link when it installs another kernel.
    started = time.time() - float(read("/proc/uptime").split()[0])
    for link in ("/vmlinuz", "/boot/vmlinuz"):
        try:
            if os.lstat(link).st_mtime > started:
                return not os.path.realpath(link).endswith("vmlinuz-" + os.uname().release)
        except OSError:
            continue
    return False


def known_services():
    units = [unit for _, *names in KNOWN_SERVICES for unit in names]
    answer = run("systemctl", "show", "--property=LoadState,UnitFileState,ActiveState,ConditionResult", *units)
    found = {}
    # One block for each unit, in the same order.
    for unit, block in zip(units, answer.strip().split("\n\n")):
        values = dict(line.split("=", 1) for line in block.splitlines() if "=" in line)
        if values.get("LoadState") == "loaded":
            running = values.get("ActiveState") in RUNS
            # Some only start under a condition, for example when there is a file with settings.
            wanted = values.get("UnitFileState") in STARTS and values.get("ConditionResult") != "no"
            found[unit] = wanted, running
    services = []
    for name, *names in KNOWN_SERVICES:
        states = [found[unit] for unit in names if unit in found]
        if states:
            enabled, running = (any(values) for values in zip(*states))
            # Somebody can also start a service by hand.
            services.append({"name": name, "enabled": enabled or running, "running": running})
    return services


def refresh_linux():
    state["system"], state["version"] = distribution()
    state["services"] = known_services()
    state["restart"] = restart_needed()
    state["updates"] = available_updates()


def refresh_system():
    if OPENMEDIAVAULT:
        refresh_openmediavault()
    else:
        refresh_linux()


def refresh_health():
    for disk in state["disks"]:
        try:
            answer = disk_health(disk["name"])
        except Exception:
            continue
        # A sleeping disk keeps what it said when it was awake.
        health[disk["name"]] = {**health.get(disk["name"], {}), "asleep": False, **answer}


def refresh_forever():
    jobs = [
        [refresh_storage, LISTS, 0],
        [refresh_containers, LISTS, 0],
        [refresh_machines, LISTS, 0],
        [refresh_system, SERVICES, 0],
        [refresh_health, DISK_HEALTH, 0],
    ]
    while True:
        for job in jobs:
            if time.monotonic() >= job[2]:
                try:
                    job[0]()
                except Exception:
                    # A tool that is missing or broken must not hide the rest.
                    pass
                job[2] = time.monotonic() + job[1]
        time.sleep(1)


def report():
    used, total = memory()
    activity = disk_activity()
    machine = "/sys/class/dmi/id/"
    names = [line.split(":", 1)[1].strip() for line in read("/proc/cpuinfo").splitlines() if line.startswith("model name")]
    # Small boards have no such table, but a name.
    board = read("/proc/device-tree/model").rstrip("\0")
    return {
        **state,
        "program": PROGRAM,
        "name": os.uname().nodename,
        "vendor": read(machine + "sys_vendor"),
        "product": read(machine + "product_name") or board,
        "board": read(machine + "board_name"),
        "processor": names[0] if names else "",
        "cores": os.cpu_count(),
        "kernel": os.uname().release,
        "uptime": float(read("/proc/uptime").split()[0]),
        "boot": read("/proc/sys/kernel/random/boot_id"),
        "cpu": processor(),
        "temperature": processor_temperature(),
        "memoryUsed": used,
        "memoryTotal": total,
        "received": traffic("rx_bytes"),
        "sent": traffic("tx_bytes"),
        "disks": [
            {**disk, **health.get(disk["name"], {}), "activity": activity.get(disk["name"])}
            for disk in state["disks"]
        ],
        "containers": [{**entry, **container_load(entry["id"])} for entry in state.get("containers", [])],
    }


def send_reports():
    threading.Thread(target=refresh_forever, daemon=True).start()
    log = Log()
    log.start()
    time.sleep(1)
    try:
        while True:
            latest = report()
            print(json.dumps({**latest, "log": log.take()}), flush=True)
            due = time.monotonic() + INTERVAL
            while (rest := due - time.monotonic()) > 0:
                if log.urgent.wait(rest):
                    # Lines that belong together often come at the same moment.
                    time.sleep(0.2)
                    print(json.dumps({**latest, "log": log.take()}), flush=True)
                    # A flood of problems must not keep the server busy.
                    time.sleep(0.8)
    except BrokenPipeError:
        # MagiRack has hung up.
        log.stop()
        os._exit(0)


# Somebody who tries it in a shell gets the reports.
asked = "" if sys.stdin.isatty() else sys.stdin.readline(1000)
if asked.strip():
    send_container_log(json.loads(asked)["log"])
else:
    send_reports()
