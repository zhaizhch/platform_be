""" A group of utility functions """

import os
import sys
import pwd
import stat
import json
import time
import types
import socket
import shutil
import pathlib
import logging
import datetime
import importlib
import subprocess
import collections

import yaml
import docker
import filelock

from . import utils_darwin

CaseInfo = collections.namedtuple('CaseInfo', ['path', 'func'])


def is_listening(pid, port):
    """ test whether a port is listening by some process """
    if sys.platform == "darwin":
        return utils_darwin.is_listening(pid, port)
    return is_listening_linux(pid, port)


def is_listening_linux(pid, port):
    """ test whether a port is listening by some process (linux version) """

    args = ["ss", "-ltnup", f"sport = :{port}"]
    with subprocess.Popen(args, stdout=subprocess.PIPE) as proc:
        proc.wait()
        for line in proc.stdout:
            line = str(line).rsplit(' ', maxsplit=1)[-1]
            line = line.strip()

            if line.find(f"pid={pid}") >= 0:
                return True

        return False


def load_package(source_path):
    """ load a folder as a python package """
    full = pathlib.Path(source_path)
    assert full.is_dir()
    init_file = pathlib.Path(full, "__init__.py")
    assert init_file.exists()

    syspath_backup = sys.path

    sys.path.insert(0, str(full))
    sys.path.insert(0, str(full.parent))

    spec = importlib.util.spec_from_file_location(full.name, init_file)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)

    # reset sys.path back
    sys.path = syspath_backup

    return mod


def is_owner(path):
    owner = path.owner()
    login_user = pwd.getpwuid(os.getuid())[0]
    return owner == login_user


def _acquire_port_lock(port):
    lockdir = pathlib.Path("/tmp/pytest-localfvt-ports")
    lockdir.mkdir(parents=True, exist_ok=True)
    if is_owner(lockdir):
        os.chmod(lockdir,
                 stat.S_IRUSR | stat.S_IWUSR | stat.S_IXUSR
                 | stat.S_IRGRP | stat.S_IWGRP | stat.S_IXGRP
                 | stat.S_IROTH | stat.S_IWOTH | stat.S_IXOTH)

    lockpath = lockdir.joinpath(str(port))
    lock = filelock.FileLock(lockpath)
    try:
        lock.acquire(timeout=0)
        if is_owner(lockpath):
            os.chmod(lockpath,
                     stat.S_IRUSR | stat.S_IWUSR
                     | stat.S_IRGRP | stat.S_IWGRP
                     | stat.S_IROTH | stat.S_IWOTH)
        return lock
    except filelock.Timeout:
        return None


MaxPortHoldTimeSecs = 1200


def release_port_locks():
    # release the previous out-dated port locks
    # see: utils::available_port for detail.
    now = time.time()
    lock_dir = pathlib.Path("/tmp/pytest-localfvt-ports")
    if not lock_dir.exists():
        return

    removable = []
    for item in lock_dir.iterdir():
        if not item.is_file():
            continue

        elapsed = now - item.stat().st_mtime
        if elapsed < MaxPortHoldTimeSecs:
            continue

        lock = filelock.FileLock(item)
        if lock.is_locked:
            continue
        removable.append(item)

    for item in removable:
        item.unlink(missing_ok=True)


def available_port():
    """ return a available port """
    while True:
        sock = socket.socket()
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        sock.bind(('', 0))
        port = sock.getsockname()[1]

        lock = _acquire_port_lock(port)
        if lock is not None:
            sock.close()
            return port, lock

        sock.close()


def copy_folder(source, target, exist_ok=False):
    """ copy a folder"""
    target.mkdir(parents=True, exist_ok=exist_ok)
    for item in source.iterdir():
        copy_to = target.joinpath(item.name)
        if item.is_dir():
            shutil.copytree(item, copy_to)
        elif item.is_file():
            shutil.copy(item, copy_to)


def list_folder(folder):
    """ list content of a folder """
    print(f"Content of folder {folder}")
    for item in folder.iterdir():
        print(f" - {item.name}")


def nested_set(d, fields, value):
    for f in fields[:-1]:
        d = d.setdefault(f, {})
    d[fields[-1]] = value


def recursive_update(default, custom):
    """ Return a dict merged from default and custom """
    if not isinstance(default, dict) or not isinstance(custom, dict):
        raise TypeError('Params of recursive_update should be dicts')

    for key in custom:
        if isinstance(custom[key], dict) and isinstance(
                default.get(key), dict):
            default[key] = recursive_update(default[key], custom[key])
        else:
            default[key] = custom[key]

    return default


def dict_to_object(d: dict):
    """ convert a dict into object """

    class Struct:
        """ The generated class """

        def __init__(self, obj):
            for k, v in obj.items():
                if isinstance(v, dict):
                    setattr(self, k, Struct(v))
                elif isinstance(v, (list, tuple)):
                    t = [Struct(x) for x in v]
                    if isinstance(v, tuple):
                        t = tuple(t)
                    setattr(self, k, t)
                else:
                    setattr(self, k, v)

        def __getitem__(self, name):
            return self.__dict__[name]

        def __repr__(self):
            fields_repr = []
            for (k, v) in self.__dict__.items():
                repr_v = repr(v)
                fields_repr.append(f"{k}: {repr_v}")
            my_repr = ", ".join(fields_repr)
            return '{%s}' % my_repr

    return Struct(d)


def json_to_object(json_str):
    def obj_hook_func(args):
        return types.SimpleNamespace(**args)
    return json.loads(json_str, object_hook=obj_hook_func)


def parse_yaml(file_path: str) -> dict:
    with open(file_path, encoding='utf-8') as f:  # demo.yaml内容同上例yaml字符串
        return yaml.safe_load(f)


def release_expired_containers():
    """ remove the expired containers """
    now = datetime.datetime.now()

    docker_cli = docker.from_env()
    containers = docker_cli.containers.list(filters={"label": ["expired"]})
    should_removed = []
    for container in containers:
        expired = float(container.labels["expired"])
        timestamp_now = datetime.datetime.timestamp(now)
        if expired < timestamp_now:
            should_removed.append(container)

    for container in should_removed:
        if container.status != "exited":
            container.stop(timeout=5)
        container.remove()


def release_expired_localfvt_tasks(workroot: pathlib.Path, max_kept=3):
    """ remove the expired tasks. """
    output = workroot.joinpath("output")
    localfvt_tasks = []
    for child in output.iterdir():
        if not child.is_dir():
            continue

        if not child.name.startswith("localfvt-"):
            continue

        if child.is_symlink():
            continue

        localfvt_tasks.append(child)

    sorted_by_mtime = sorted(localfvt_tasks,
                             key=lambda x: x.stat().st_mtime,
                             reverse=True)
    if len(sorted_by_mtime) > max_kept:
        for item in sorted_by_mtime[max_kept:]:
            shutil.rmtree(item.resolve(), ignore_errors=True)
            logging.info("%s is removed.", item.name)
