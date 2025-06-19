
from __future__ import annotations

import re
import os
import uuid
import string
import pathlib
import logging
import tempfile
import functools

import yaml

from . import utils


class MetaTemplate(string.Template):
    """ Change the id pattern. """
    idpattern = r'[a-zA-Z][_A-Za-z0-9:\-\.]*'


class InstanceMetaPool:
    def __init__(self, parent):
        self._metas: dict[str, InstanceMeta] = {}
        self._parent = parent

    def save_to_dict(self):
        all_metas = {}
        for name, meta in self._metas.items():
            inst_dict = meta.save_to_dict()
            all_metas[name] = inst_dict

        return all_metas

    def load_from_dict(self, ctx, dct):
        for name, inst_dict in dct.items():
            self._metas[name] = InstanceMeta(inst_dict, ctx, apply_patch=False)

    def _open_meta_file(self, meta_file: pathlib.Path):
        essential_fields = ["name", "kind", "meta", "localfvt"]
        with open(meta_file, "r", encoding="utf-8") as meta_fd:
            content = meta_fd.read()
            origin = yaml.load(content, Loader=yaml.FullLoader)

            for field in essential_fields:
                assert field in origin
            assert "scope" in origin["localfvt"]

            return origin["name"], origin["localfvt"]["scope"], origin

    def load_metas(self, meta_dir: pathlib.Path, ctx, scope_filter: str):
        meta_files = meta_dir.glob("[!.]*.yaml")
        for meta_file in meta_files:
            name, scope, origin = self._open_meta_file(meta_file)
            if scope != scope_filter:
                continue

            self._metas[name] = InstanceMeta(origin, ctx)

        self.analysis()

    def get(self, inst_name, key):
        if inst_name in self._metas:
            return self._metas[inst_name].get(key)

        if self._parent is not None:
            return self._parent.get(inst_name, key)

        return None

    def analysis(self):
        for name, meta in self._metas.items():
            _, global_keys = meta.unknown_keys

            flatten = {}
            for (inst_name, key) in global_keys:
                value = self.get(inst_name, key)
                assert value is not None, \
                    f"cannot find {inst_name}:{key} in {name}."
                flatten[f"{inst_name}:{key}"] = value
            meta.fill_in(flatten)

            local_keys, global_keys = meta.unknown_keys
            assert len(local_keys) == 0, f"{local_keys}"
            assert len(global_keys) == 0, f"{global_keys}"

    def items(self):
        for name, meta in self._metas.items():
            yield (name, meta)


class InstanceMeta:
    def __init__(self, origin, ctx, apply_patch=True):
        self._port_locks = []

        self._name, self._kind = origin["name"], origin["kind"]
        self._meta, self._localfvt = origin["meta"], origin["localfvt"]

        self._exposes = origin.get("exposes", {})
        self._commands = origin.get("commands", {})

        if apply_patch:
            self._apply_localfvt_patches(ctx)

        local_keys, global_keys = self.unknown_keys
        logging.info("inst_meta %s unknown_keys, local:%s, global:%s",
                     self._name, local_keys, global_keys)
        if len(local_keys) > 0:
            values = {}
            for key in local_keys:
                values[key] = self.get(key)

            self.fill_in(values)

    def __del__(self):
        for lock in self._port_locks:
            lock.release()
        self._port_locks = []

    def save_to_dict(self) -> dict[str, any]:
        return {
            "name": self._name,
            "kind": self._kind,
            "meta": self._meta,
            "exposes": self._exposes,
            "commands": self._commands,
            "localfvt": self._localfvt,
        }

    def _apply_localfvt_patches(self, ctx):
        if "patches" not in self._localfvt:
            return

        patches = self._localfvt["patches"]
        for patch in patches:
            action = patch["action"]
            if action == "allocate-port":
                target = patch["target"]

                port, lock = utils.available_port()
                self.set(target, port)
                self._port_locks.append(lock)
            elif action == "append-uid":
                target = patch["target"]

                old_name = self.get(target)
                uid = uuid.uuid4()
                new_name = f"{old_name}_{uid.hex}"
                self.set(target, new_name)
            elif action == "create-temp-dir":
                target = patch["target"]
                target_name = target.split(".")[-1]
                tempdir = tempfile.mkdtemp(
                    prefix=f"{self._name.lower()}-{target_name.lower()}-",
                    dir=ctx.tmpdir.absolute())
                self.set(target, tempdir)
                assert os.path.exists(tempdir), \
                    f"expected path exists: {tempdir}"
            elif action == "local-endpoint":
                target = patch["target"]

                old_value = self.get(target)
                m = re.match(r"\$\{(.+)\}", old_value)
                assert len(m.groups()) == 1
                new_value = f"localhost:${{{m.groups()[0]}.port}}"
                self.set(target, new_value)
            elif action == "append-kv-pairs":
                target = patch["target"]
                append_values = patch["values"]

                values = self.get(target)
                for k, v in append_values.items():
                    values[k] = v
                self.set(target, values)
            else:
                assert False, f"unknown localfvt.patch action:{action} in {self._name}"

    def _select_section(self, section):
        section_obj = self._meta
        if section == "meta":
            section_obj = self._meta
        elif section == "exposes":
            section_obj = self._exposes
        elif section == "commands":
            section_obj = self._commands
        else:
            raise Exception(f"Unknown section {section}")
        return section_obj

    def get(self, path):
        logging.info("get %s from instance_meta:%s", path, self._name)

        fields = path.split(".")
        section = self._select_section(fields[0])
        return functools.reduce(dict.get, fields[1:], section)

    def set(self, path, value):
        logging.info("set %s to instance_meta:%s", path, self._name)

        fields = path.split(".")
        section = self._select_section(fields[0])
        utils.nested_set(section, fields[1:], value)

    def _recursive_substitute(self, obj, mappings):
        new_obj = obj
        if isinstance(obj, str):
            tmpl = MetaTemplate(obj)
            new_obj = tmpl.safe_substitute(mappings)
        elif isinstance(obj, dict):
            new_obj = {}
            for k, v in obj.items():
                new_value = self._recursive_substitute(v, mappings)
                new_obj[k] = new_value
        elif isinstance(obj, (list, tuple)):
            new_obj = []
            for item in obj:
                new_obj.append(self._recursive_substitute(item, mappings))
        return new_obj

    def _recursive_unknown_keys(self, obj, local_keys, global_keys):
        if isinstance(obj, str):
            all_found = MetaTemplate.pattern.findall(obj)
            for item in all_found:
                if len(item) != 4:
                    continue

                if item[0] != '' or item[1] != '' or item[3] != '':
                    continue

                key = item[2]
                parts = key.split(":")
                if len(parts) == 1:
                    local_keys.add(key)
                else:
                    global_keys.add((parts[0], parts[1]))
        elif isinstance(obj, dict):
            for _, v in obj.items():
                self._recursive_unknown_keys(v, local_keys, global_keys)
        elif isinstance(obj, (list, tuple)):
            for item in obj:
                self._recursive_unknown_keys(item, local_keys, global_keys)

    def fill_in(self, values):
        self._meta = self._recursive_substitute(self._meta, values)
        self._commands = self._recursive_substitute(self._commands, values)
        self._exposes = self._recursive_substitute(self._exposes, values)

    @ property
    def name(self) -> str:
        return self._name

    @ property
    def kind(self) -> str:
        return self._kind

    @ property
    def meta(self) -> dict[str, any]:
        return self._meta

    @ property
    def exposes(self) -> dict[str, any]:
        return self._exposes

    @ property
    def commands(self) -> dict[str, any]:
        return self._commands

    @ property
    def unknown_keys(self):
        local_keys, global_keys = set(), set()
        self._recursive_unknown_keys(self._meta, local_keys, global_keys)
        self._recursive_unknown_keys(self._exposes, local_keys, global_keys)
        self._recursive_unknown_keys(self._commands, local_keys, global_keys)

        return list(local_keys), list(global_keys)

    def __repr__(self):
        return f"{self._name}, meta:{self._meta}, exposes:{self._exposes}, commands:{self._commands}"
