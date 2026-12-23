#!/usr/bin/python3 -I
"""Does one thing for the creature on its own computer (ADR 0031).

It takes a DeskRequest on its input and answers with a DeskReply. It runs as root and
does nothing itself: every command, and every look at a file, runs as the creature, in a
room of its own with no network, little memory, little time and nothing to write to but
its home.
"""
import json
import os
import subprocess
import sys
import threading
import time

HOME = "/home/islander"
SECONDS = 20  # for one command
FLOOD = 256 * 1024  # bytes of output, and then it is stopped
MOST = 6000  # letters that are shown

ROOM = [
    "PrivateNetwork=yes", "RestrictAddressFamilies=AF_UNIX", "MemoryMax=600M", "MemorySwapMax=0", "TasksMax=64", "LimitFSIZE=50M", "LimitCORE=0",
    "CPUQuota=80%", "CPUWeight=10", "KillSignal=SIGKILL", "TimeoutStopSec=3", "OOMPolicy=kill",
    "NoNewPrivileges=yes", "CapabilityBoundingSet=", "RestrictSUIDSGID=yes", "RestrictNamespaces=yes", "LockPersonality=yes", "RestrictRealtime=yes",
    "ProtectSystem=strict", "ProtectHome=tmpfs", "BindPaths=" + HOME, "TemporaryFileSystem=/tmp:size=64M,mode=1777 /var/tmp:size=64M,mode=1777 /dev/shm:size=64M,mode=1777",
    "InaccessiblePaths=-/mnt/lima-cidata -/var/lib/cloud -/run/cloud-init -/etc/ssh -/run/log -/var/log -/run/dbus -/run/ssh-unix-local -/run/systemd/journal -/run/systemd/notify -/run/systemd/private -/run/uuidd",
    "PrivateDevices=yes", "PrivateIPC=yes", "ProtectClock=yes", "ProtectControlGroups=yes", "ProtectKernelLogs=yes", "ProtectKernelModules=yes", "ProtectKernelTunables=yes",
    "ProtectHostname=yes", "ProtectProc=invisible", "SystemCallArchitectures=native", "SystemCallFilter=@system-service", "SystemCallErrorNumber=EPERM", "UMask=0077",
]

WRITE = "import os,sys\np=sys.argv[1]\nos.makedirs(os.path.dirname(p) or '.',exist_ok=True)\nopen(p,'wb').write(sys.stdin.buffer.read())\nprint(os.path.getsize(p),'bytes')"
READ = "import sys\nsys.stdout.buffer.write(open(sys.argv[1],'rb').read(65536))"
LIST = """import json,os,re
ok=re.compile(r'[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}(/[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}){0,5}')
out,n=[],0
for d,dirs,files in os.walk('.'):
    dirs[:]=[x for x in dirs if not x.startswith(('.','__'))]
    for f in files:
        n+=1
        p=os.path.relpath(os.path.join(d,f),'.')
        if ok.fullmatch(p) and len(p)<=200:
            try: s=os.lstat(p)
            except OSError: continue
            out.append((-s.st_mtime,p,s.st_size))
    if n>5000: break
print(json.dumps([{'path':p,'bytes':b} for _,p,b in sorted(out)[:40]]))"""
PACK = """import os,sys,tarfile
t=tarfile.open(fileobj=sys.stdout.buffer,mode='w|')
if os.path.isdir('public') and not os.path.islink('public'):
    os.chdir('public')
    for d,dirs,files in os.walk('.'):
        for f in sorted(files):
            p=os.path.relpath(os.path.join(d,f),'.')
            if os.path.islink(p) or not os.path.isfile(p): continue
            i=tarfile.TarInfo(p)
            i.size=os.path.getsize(p)
            with open(p,'rb') as r: t.addfile(i,r)
t.close()"""


def inside(name, argv, given=b"", seconds=SECONDS, most=FLOOD, apart=False):
    """Runs argv as the creature. Returns its output, how it ended, and whether it was stopped."""
    unit = "stroke-%s.service" % name
    cmd = ["systemd-run", "--quiet", "--pipe", "--wait", "--collect", "--unit", unit, "--uid=islander", "--gid=islander", "--working-directory=" + HOME,
           "--setenv=HOME=" + HOME, "--setenv=USER=islander", "--setenv=LANG=C.UTF-8", "--setenv=TERM=dumb", "--setenv=PATH=/usr/local/bin:/usr/bin:/bin:/usr/games"]
    for p in ROOM + ["RuntimeMaxSec=%d" % seconds]:
        cmd += ["--property=" + p]
    began = time.monotonic()
    p = subprocess.Popen(cmd + ["--"] + argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL if apart else subprocess.STDOUT)

    def feed():
        try:
            p.stdin.write(given)
            p.stdin.close()
        except OSError:
            pass

    threading.Thread(target=feed, daemon=True).start()
    out, stopped = b"", False
    while True:
        more = p.stdout.read1(65536)
        if not more:
            break
        out += more
        if len(out) > most:
            stopped = True
            subprocess.run(["systemctl", "kill", "--signal=KILL", unit], stderr=subprocess.DEVNULL)
            break
    p.stdout.close()
    try:
        ended = p.wait(10)
    except subprocess.TimeoutExpired:
        p.kill()
        ended = p.wait()
    return out[:most], ended & 255, stopped or time.monotonic() - began >= seconds


def shown(raw):
    """The text as one would see it, without anything that steers a screen."""
    text = raw.decode("utf-8", "replace").replace("\r\n", "\n").replace("\r", "\n")
    text = "".join(c for c in text if c in "\n\t" or c.isprintable())
    if len(text) <= MOST:
        return text, False
    return text[: MOST * 2 // 3] + "\n[…]\n" + text[-(MOST // 3 - 10):], True


def pack():
    """Writes the folder public to the output, as the creature sees it."""
    raw, ended, _ = inside("pack-%d" % time.monotonic_ns(), ["/usr/bin/python3", "-I", "-c", PACK], most=24 * 1024 * 1024, apart=True)
    if ended:
        sys.exit("it could not be packed")
    sys.stdout.buffer.write(raw)


def main():
    if sys.argv[1:] == ["pack"]:
        return pack()
    r = json.loads(sys.stdin.buffer.read(200_000))
    name = r["id"].replace("_", "-")
    reply = {"id": r["id"], "shown": ""}
    if r["do"] == "run":
        raw, ended, late = inside(name, ["/bin/bash", "-c", r["command"]])
        reply["exit"] = ended
        if late:
            reply["refused"] = "late"
    elif r["do"] == "write":
        raw, ended, _ = inside(name, ["/usr/bin/python3", "-I", "-c", WRITE, r["path"]], r.get("text", "").encode())
        reply["exit"] = ended
    else:
        raw, ended, _ = inside(name, ["/usr/bin/python3", "-I", "-c", READ, r["path"]])
        reply["exit"] = ended
    if ended and r["do"] != "run":
        raw = raw.strip().rsplit(b"\n", 1)[-1]  # what went wrong, without where in this program
    reply["shown"], cut = shown(raw)
    if cut:
        reply["cut"] = True
    try:
        reply["files"] = json.loads(inside(name + "-list", ["/usr/bin/python3", "-I", "-c", LIST], seconds=10)[0])
    except ValueError:
        reply["files"] = []
    json.dump(reply, sys.stdout)


main()
