""" Define the class Context. """
from __future__ import annotations

import os
import uuid
import time
import shutil
import pathlib

import yaml
import pytest
import filelock

from . import utils
from . import baseenv
from . import instance
from . import instance_meta

from test.framework.instance import HealthCheckable, InstanceFactory, Startable


class GlobalContext:
    def __init__(self, uid, workroot):
        self._uid = uid

        self._workroot = workroot

        self._cwd = workroot.joinpath(f"output/localfvt-{self._uid}")

        worker_id = 0
        if "PYTEST_XDIST_WORKER" in os.environ:
            worker_id = os.environ["PYTEST_XDIST_WORKER"]

        workers_dir = self._cwd.joinpath("workers")
        workers_dir.mkdir(parents=True, exist_ok=True)

        self._lockfile = workers_dir.joinpath(f"{worker_id}.lock")
        self._lock = filelock.FileLock(self._lockfile)
        self._lock.acquire()

        self._cwd.mkdir(parents=True, exist_ok=True)

        lock_file = self._cwd.joinpath("global-context.lock")
        done_file = self._cwd.joinpath("global-context.done")

        self._is_owner = False

        self._baseenvs = {}

        bins_benv = baseenv.BaseEnv("bins", self._cwd, workroot)

        global_context_file = self._cwd.joinpath("global-context.yaml")
        with filelock.FileLock(lock_file):
            if not done_file.exists():
                packages = []
                bins_tar = workroot.joinpath("./output/bins.tar")
                packages.append(bins_tar)
                bins_benv.create_as_owner(packages)

                baseenvs_dict = {
                    bins_benv.name: bins_benv.save_to_dict()
                }
                content = yaml.dump(baseenvs_dict)
                global_context_file.write_text(content)

                self._is_owner = True

                last_link = workroot.joinpath("output/localfvt-last")
                if last_link.exists():
                    last_link.unlink()
                last_link.symlink_to(self._cwd)

                utils.release_port_locks()
                utils.release_expired_containers()
                utils.release_expired_localfvt_tasks(workroot)

                done_file.touch()
            else:
                content = global_context_file.read_text()
                baseenvs_dict = yaml.load(content, Loader=yaml.FullLoader)

                bins_benv.create_as_follower(self, baseenvs_dict["bins"])

                self._is_owner = False

            self._baseenvs[bins_benv.name] = bins_benv

        import sys
        self._prev_syspath = sys.path
        sys.path.insert(0, str(workroot.joinpath("output/pb2_py")))

    def _join_all_session(self):
        workers_dir = self._cwd.joinpath("workers")

        all_acquired = False
        while not all_acquired:
            all_acquired = True
            for lockfile in workers_dir.iterdir():
                lock = filelock.FileLock(lockfile)
                try:
                    lock.acquire(timeout=0)
                except filelock.Timeout:
                    all_acquired = False

            if not all_acquired:
                time.sleep(0.5)

    def destroy(self):
        if self._is_owner:
            self._destroy_owner()
        else:
            self._destroy_not_owner()
    
    def _destroy_owner(self):
        self._lock.release()
        self._join_all_session()

        # 清理所有 baseenv 中的实例
        for _, benv in self._baseenvs.items():
            for _, inst in benv._instances.items():
                try:
                    inst.destroy()
                except Exception as e:
                    print(f"Warning: Failed to destroy instance {inst}: {e}")
            benv._instances = {}

        if self._prev_syspath is not None:
            import sys
            sys.path = self._prev_syspath
    
    def _destroy_not_owner(self):
        # 清理所有 baseenv 中的实例
        for _, benv in self._baseenvs.items():
            benv._instances = {}

        self._lock.release()

        if self._prev_syspath is not None:
            import sys
            sys.path = self._prev_syspath

    def create_session(self, baseenv_name):
        uid = uuid.uuid4()
        session_cwd = self._cwd.joinpath(f"sessions/{uid.hex}")
        session_cwd.mkdir(parents=True)

        benv = self.baseenv(baseenv_name)

        return SessionContext(uid, session_cwd, self, benv)

    def release_session(self, session):
        uid = session.uid
        session_cwd = self._cwd.joinpath(f"sessions/{uid.hex}")
        shutil.rmtree(session_cwd)

    def reset_instances(self, case_ctx: Context):
        for _, benv in self._baseenvs.items():
            benv.reset_instances(case_ctx)

    def baseenv(self, name):
        return self._baseenvs[name]

    def metas(self, name):
        return self._baseenvs[name].metas

    @property
    def cwd(self):
        return self._cwd

    @property
    def workroot(self):
        return self._workroot


class SessionContext:
    """ Wrap the shared resource of a pytest session.
        This class assumes that a session is running as a process.
    """

    def __init__(self, uid, cwd, parent: GlobalContext, benv: baseenv.BaseEnv):
        self._uid = uid
        self._cwd = cwd
        self._parent = parent
        self._baseenv = benv

        self._context = None

        self._metas = instance_meta.InstanceMetaPool(self.baseenv.metas)

        meta_dir = self.baseenv.cwd.joinpath("meta")
        self._metas.load_metas(meta_dir, self, scope_filter="session")

        self._instances = {}
        for name, inst_meta in self._metas.items():
            inst = InstanceFactory.create(inst_meta, self)
            self._instances[name] = inst

    def destroy(self):
        for _, inst in self._instances.items():
            inst.destroy()
        self._instances = {}

    @property
    def uid(self):
        return self._uid

    @property
    def cwd(self):
        return self._cwd

    @property
    def baseenv(self):
        return self._baseenv

    @property
    def parent(self):
        return self._parent

    @property
    def metas(self):
        return self._metas

    def create_context(self):
        """ Create a new context object (each case) """
        assert self._context is None

        uid = uuid.uuid4()

        # build working directory for running case.
        cwd = self._cwd.joinpath(f"{uid.hex}")
        utils.copy_folder(self.baseenv.cwd, cwd)

        self._context = Context(uid, cwd, self)
        self.reset_instances(self._context)

        return self._context

    def release_context(self, ctx):
        """ Release a context object """
        assert self._context is not None
        assert self._context.uid == ctx.uid

        shutil.rmtree(ctx.cwd)

        self._context = None

    def get_instance_as_kind(self, name, kind):
        if name not in self._instances:
            return None

        inst = self._instances[name]
        assert inst.kind == kind

        return inst

    def reset_instances(self, case_ctx: Context):
        self.parent.reset_instances(case_ctx)

        for _, inst in self._instances.items():
            if isinstance(inst, instance.Resetable):
                inst.reset(case_ctx)


class Context:
    """ The running environment of a test case. """

    def __init__(self, uid, cwd, parent):
        self._uid = uid
        self._cwd = cwd

        self._parent = parent

        self.logdir.mkdir(exist_ok=False)
        self.tmpdir.mkdir(exist_ok=False)

        self._metas = instance_meta.InstanceMetaPool(parent.metas)
        meta_dir = self._cwd.joinpath("meta")
        self._metas.load_metas(meta_dir, self, scope_filter="case")

        self._instances = {}
        for name, inst_meta in self._metas.items():
            inst = InstanceFactory.create(inst_meta, self)
            self._instances[name] = inst

    def destroy(self):
        for _, inst in self._instances.items():
            inst.destroy()
        self._instances = {}

    def get_instance_as_kind(self, name, kind):
        if name not in self._instances:
            return self._parent.get_instance_as_kind(name, kind)

        inst = self._instances[name]
        assert inst.kind == kind

        return inst

    def grpc_server(self, server_name):
        """ return a grpc server instance """
        inst = self.get_instance_as_kind(server_name, "grpc-server")
        assert inst is not None

        return inst

    def http_server(self, server_name):
        """ return a grpc server instance """
        inst = self.get_instance_as_kind(server_name, "http-server")
        assert inst is not None

        return inst

    def pgsql_database(self, name):
        """ return a pgsql database instance """
        inst = self.get_instance_as_kind(name, "pgsql-db")
        assert inst is not None

        return inst

    def redis_server(self, name):
        """ return a redis server instance """
        inst = self.get_instance_as_kind(name, "redis-server")
        assert inst is not None

        return inst

    def mq_server(self, name):
        """ return a mq server instance """
        inst = self.get_instance_as_kind(name, "mq-server")
        assert inst is not None

        return inst

    def minio_server(self, name):
        """ return a minio server instance """
        inst = self.get_instance_as_kind(name, "minio-server")
        assert inst is not None

        return inst

    def platformctl(self, name):
        """ return a platformctl instance """
        inst = self.get_instance_as_kind(name, "platformctl-cli")
        assert inst is not None

        return inst

    def start_all(self, checkHealth=True):
        """ start all the servers """
        for _, inst in self._instances.items():
            if isinstance(inst, Startable):
                inst.start()

        if checkHealth:
            for _, inst in self._instances.items():
                if isinstance(inst, HealthCheckable):
                    inst.wait_health()
                    continue

    @property
    def logdir(self):
        """ return the logs directory. """
        return self._cwd.joinpath("logs")

    @property
    def tmpdir(self):
        """ return the tmp directory. """
        return self._cwd.joinpath("tmp")

    @property
    def cwd(self):
        """ return the directory that this case running at. """
        return self._cwd

    @property
    def uid(self):
        """ return the unique id of this context object """
        return self._uid

    @property
    def parent(self):
        return self._parent

    @property
    def metas(self):
        return self._metas

    def backup_failure(self, backup_to: pathlib.Path, item: pytest.Item, call: pytest.CallInfo):
        """ backup all the necessary information if test case failed. """
        utils.copy_folder(self._cwd, backup_to)

        fail_info_file = backup_to.joinpath("failure_info")
        fail_info_file.write_text(str(call.excinfo.getrepr()))
