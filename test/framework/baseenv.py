
import tarfile
import pathlib

from test.framework import context, instance, instance_meta
from typing import List


class BaseEnv:
    def __init__(self, name, parent_cwd, workroot):
        self._name = name
        self._workroot = workroot
        self._cwd = parent_cwd.joinpath(f"base/{self._name}")

        self._instances = {}

    def __del__(self):
        for _, inst in self._instances.items():
            inst.destroy()
        self._instances = {}

    def create_as_owner(self, packages: List[pathlib.Path]):
        """ The first process who do the actual work. """
        for filepath in packages:
            assert filepath.is_file(
            ), f"built package {filepath} doesn't exist."

            opened = tarfile.open(filepath)
            opened.extractall(path=self.cwd)
            opened.close()

        self._metas = instance_meta.InstanceMetaPool(parent=None)
        meta_dir = self.cwd.joinpath("meta")
        self._metas.load_metas(meta_dir, self, scope_filter="global")

        for _, meta in self._metas.items():
            inst = instance.InstanceFactory.create(meta, self)
            self._instances[inst] = inst

    def create_as_follower(self, ctx, dct):
        """ reused the resources created by owner """
        self._name = dct["name"]
        self._workroot = pathlib.Path(dct["workroot"])
        self._cwd = pathlib.Path(dct["cwd"])

        metas_dict = dct["metas"]
        self._metas = instance_meta.InstanceMetaPool(parent=None)
        self._metas.load_from_dict(ctx, metas_dict)

    def save_to_dict(self):
        metas_dict = self._metas.save_to_dict()

        result = {
            "name": self._name,
            "cwd": str(self._cwd),
            "workroot": str(self._workroot),
            "metas": metas_dict
        }
        return result

    @property
    def name(self):
        """ the name of the base environment. """
        return self._name

    @property
    def cwd(self):
        """ the directory where to put the extract files. """
        return self._cwd

    @property
    def metas(self):
        """ instance metas of this baseenv """
        return self._metas

    @property
    def is_owner(self):
        return self._is_owner

    def reset_instances(self, case_ctx: 'context.Context'):
        for _, inst in self._instances.items():
            if isinstance(inst, instance.Resetable):
                inst.reset(case_ctx)
