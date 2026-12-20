"""Share identical W7 checkpoint blocks on macOS after the suite finishes."""

import ctypes
import hashlib
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile


def identity(path):
    entry = path.lstat()
    if (not stat.S_ISREG(entry.st_mode) or entry.st_nlink != 1
            or entry.st_uid != os.getuid() or stat.S_IMODE(entry.st_mode) != 0o600):
        raise ValueError(f"Expected a private single-link checkpoint at {path}")
    return (entry.st_dev, entry.st_ino, entry.st_size, entry.st_mtime_ns, entry.st_ctime_ns)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").digest()


def share(root, checkpoints):
    clone = ctypes.CDLL(None, use_errno=True).clonefile
    clone.argtypes = [ctypes.c_char_p, ctypes.c_char_p, ctypes.c_int]
    clone.restype = ctypes.c_int
    seen = {}
    count = size = 0
    with tempfile.TemporaryDirectory(dir=root) as tmp:
        copy = Path(tmp) / "checkpoint"
        for name in checkpoints:
            path = root / name
            if path.resolve(strict=True) != path or not path.is_relative_to(root):
                raise ValueError(f"Unexpected checkpoint path {path}")
            before = identity(path)
            key = digest(path)
            if key not in seen:
                seen[key] = path
                continue
            original = seen[key]
            identity(original)
            if clone(os.fsencode(original), os.fsencode(copy), 0):
                code = ctypes.get_errno()
                raise OSError(code, os.strerror(code), path)
            # A clone has an independent inode. Verify bytes before the
            # atomic swap and retain the original on any error.
            if (identity(copy)[:2] == identity(original)[:2] or digest(copy) != key
                    or identity(path) != before):
                raise ValueError(f"Changed checkpoint or invalid clone at {path}")
            os.replace(copy, path)
            count += 1
            size += before[2]
    print(f"Cloned {count} duplicate checkpoints ({size} bytes)", flush=True)


if __name__ == "__main__":
    if len(sys.argv) != 3 or sys.platform != "darwin":
        sys.exit("Use share-checkpoints.py SUITE_DIR DRY_RUN_TXT on macOS")
    directory = Path(sys.argv[1]).resolve(strict=True)
    check = ["node", Path(__file__).with_name("check-storage.mjs"), directory, sys.argv[2]]
    with tempfile.TemporaryDirectory() as temp:
        listing = Path(temp) / "verified"
        subprocess.run([*check, listing], check=True)
        share(directory, listing.read_text().splitlines())
    subprocess.run(check, check=True)
