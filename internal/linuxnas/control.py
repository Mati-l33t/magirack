#!/usr/bin/python3 -I
"""Starts, stops or restarts one Docker container or virtual machine for MagiRack.

It reads one line of JSON, for example
{"kind": "container", "name": "web", "action": "reboot"}, answers with one
line and ends. Everything that is not in the lists below is refused.
"""

import http.client
import json
import os
import socket
import subprocess
import sys

DOCKER = "/var/run/docker.sock"
CONTAINER = {"start": "start", "shutdown": "stop", "reboot": "restart", "stop": "kill"}
MACHINE = {"start": "start", "shutdown": "shutdown", "reboot": "reboot", "stop": "destroy"}
DRIVERS = {"vm": "qemu:///system", "lxc": "lxc:///system"}


class Refused(Exception):
    pass


class Docker(http.client.HTTPConnection):
    def connect(self):
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.settimeout(80)
        self.sock.connect(DOCKER)


def docker(method, path):
    connection = Docker("localhost")
    connection.request(method, path)
    response = connection.getresponse()
    body = response.read()
    connection.close()
    # Docker answers 304 when the container is already in this state.
    if response.status >= 400:
        raise Refused(json.loads(body).get("message", "Docker refused"))
    return json.loads(body) if body else None


def container(name, action):
    if not os.path.exists(DOCKER):
        raise Refused("Docker is not running")
    for entry in docker("GET", "/containers/json?all=1"):
        # A container that is being removed can have no name.
        if name in [known.lstrip("/") for known in entry["Names"][:1]]:
            docker("POST", "/containers/%s/%s" % (entry["Id"], CONTAINER[action]))
            return
    raise Refused("There is no container with this name")


def virsh(driver, *command):
    result = subprocess.run(
        ("virsh", "-q", "-c", driver) + command, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        env={"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL": "C.UTF-8"}, timeout=60, check=False,
        encoding="utf-8", errors="replace",
    )
    if result.returncode != 0:
        raise Refused(result.stderr.strip().replace("error: ", "") or "virsh failed")
    return result.stdout


def machine(kind, name, action):
    names = virsh(DRIVERS[kind], "list", "--all", "--name").splitlines()
    if name not in names or name.startswith("-"):
        raise Refused("There is no virtual machine with this name")
    virsh(DRIVERS[kind], MACHINE[action], "--domain", name)


def main():
    order = json.loads(sys.stdin.readline(4096))
    kind, name, action = order["kind"], order["name"], order["action"]
    if kind == "check":
        return
    if action not in CONTAINER or not isinstance(name, str):
        raise Refused("Unknown action")
    if kind == "container":
        container(name, action)
    elif kind in DRIVERS:
        machine(kind, name, action)
    else:
        raise Refused("Unknown kind")


try:
    main()
    print(json.dumps({"done": True}))
except Refused as refusal:
    print(json.dumps({"error": str(refusal)[:300]}))
except (KeyError, TypeError, ValueError):
    print(json.dumps({"error": "The request is not valid"}))
except (OSError, subprocess.SubprocessError, http.client.HTTPException) as problem:
    print(json.dumps({"error": str(problem)[:300]}))
