""" Define class to operate grpc server. """
import time
import logging
import subprocess
import collections

import grpc
from grpc_health.v1 import health_pb2, health_pb2_grpc

from . import interceptor
from . import utils
from . import process
from . import http_client
from . import instance
from . import expose as exp

GRpcStubRef = collections.namedtuple('GRpcStubRef', ['package', 'classpath'])


class GRpcEndpoint(exp.Expose, instance.HealthCheckable):
    """ An grpc endpoint """

    def __init__(self, name, ep_meta, parent):
        self._name = name
        self._parent = parent
        self._port = int(ep_meta["port"])

        self._services = {}

        svc_metas = ep_meta["services"]
        for _, svc_meta in enumerate(svc_metas):
            svc_name = svc_meta["name"]
            svc_pystub = svc_meta["pystub"]

            parts = svc_pystub.split(":")
            assert len(parts) >= 1 and len(parts) < 3
            if len(parts) == 1:
                package, classpath = parts[0], None
            elif len(parts) == 2:
                package, classpath = parts[0], parts[1]

            stub_ref = GRpcStubRef(package=package,
                                   classpath=classpath)

            self._services[svc_name] = stub_ref

    @property
    def port(self) -> int:
        """ the port number """
        return self._port

    def ready(self):
        listening = utils.is_listening(self._parent.pid, self._port)
        if not listening:
            return False
        return True

    def health(self):
        channel = grpc.insecure_channel(f"localhost:{self._port}")
        stub = health_pb2_grpc.HealthStub(channel)
        try:
            response = stub.Check(health_pb2.HealthCheckRequest(service=""), timeout=2)
            return response.status == health_pb2.HealthCheckResponse.SERVING
        except grpc.RpcError:
            return False

    @property
    def kind(self):
        return "grpc-endpoint"

    def make(self):
        pass

    def client(self, service):
        """ return the grpc stub """
        stub_ref = self._services[service]
        #parts = stub_ref.classpath.split(".")

        curr_mod = __import__(stub_ref.package, fromlist=[stub_ref.classpath])
        stub_class = getattr(curr_mod, stub_ref.classpath)

        channel = grpc.insecure_channel(f"localhost:{self._port}")
        channel = grpc.intercept_channel(
            channel, interceptor.ExceptionClientInterceptor())
        return stub_class(channel)

    def info(self):
        return {
            "name": self._name,
            "port": str(self.port),
            "kind": "grpc-endpoint"
        }

# pylint: disable=too-few-public-methods


class HttpEndpoint(exp.Expose):
    """ HTTP endpoint """

    def __init__(self, name, ep_meta, parent):
        self._name = name
        self._parent = parent
        self._port = ep_meta["port"]

    def client(self):
        """ a http.client.HttpClient object """
        return http_client.HttpClient(self._port)

    def kind(self):
        return "http-endpoint"

    def ready(self):
        return utils.is_listening(self._parent.pid, self._port)

    def make(self):
        pass

    def info(self):
        return {
            "name": self._name,
            "port": str(self.port),
            "kind": "http-endpoint"
        }

    @property
    def port(self) -> int:
        return self._port


class GRpcServer(instance.Instance, instance.Startable, instance.HealthCheckable):
    """ A grpc server instance """

    def __init__(self, inst_meta, ctx):
        super(GRpcServer, self).__init__(inst_meta)

        # Dirs
        self._dirs = self.meta.get("dirs", {})

        # Environment variables
        self._env = self.meta.get("env", {})

        # Exposes
        self._exposes_meta = inst_meta.exposes

        # Commands
        self._start_command = inst_meta.commands['start']
        logging.info(f"grpc-server start command: {' '.join(self._start_command)}")
        if self._env:
            logging.info(f"grpc-server env variables: {self._env}")

        self._logdir = ctx.logdir
        self._logdir.mkdir(parents=True, exist_ok=True)
        self._process = process.Process(name=self.name,
                                        start=self._start_command,
                                        stop=None,
                                        cwd=ctx.cwd,
                                        logdir=self._logdir,
                                        shell=False,
                                        env=self._env)

    @property
    def dirs(self):
        """ return dirs in meta """
        return self._dirs

    def create(meta, ctx):
        return GRpcServer(meta, ctx)

    def create_exposes(self):
        result = {}
        for name, meta in self._exposes_meta.items():
            assert "kind" in meta

            ex_kind = meta["kind"]
            if ex_kind == "grpc-endpoint":
                endpoint = GRpcEndpoint(name, meta, self)
            elif ex_kind == "http-endpoint":
                endpoint = HttpEndpoint(name, meta, self)
            else:
                assert False, f"unknown expose kind \
                    or this kind is not supported by GRpcServer: {ex_kind}"

            result[name] = endpoint

        return result

    def destroy(self):
        if self._process is not None:
            self._process.stop()

    def client(self, endpoint="default", **kwargs):
        """ return a specific endpoint """
        endpoint = self.expose(
            name=endpoint, cls=(GRpcEndpoint, HttpEndpoint))
        return endpoint.client(**kwargs)

    def start(self, timeout=30):
        """ start the server """
        self._process.start()
        self.wait_ready(interval=0.2, timeout=timeout)

    def health(self):
        exposes = self.all_exposes()
        for _, expose in exposes.items():
            if not isinstance(expose, instance.HealthCheckable):
                continue

            health = expose.health()
            if not health:
                return False

        return True

    @property
    def pid(self):
        assert self._process is not None, \
            f"server {self.name} is not started?"

        return self._process.pid

    def stop(self):
        """ stop the server """
        return self._process.stop()

    def access_log(self, start_idx=0, ignore_healthcheck=True):
        """ return the access logs started from a specific line. """
        lower_name = self.name.lower()
        log_file = self._logdir.joinpath(f"{lower_name}.access.log")
        assert log_file.is_file()

        curr_idx = 0
        logs = []
        with log_file.open() as log_fd:
            while True:
                line = log_fd.readline().strip()
                if not line:
                    break
                if curr_idx >= start_idx:
                    log_obj = utils.json_to_object(line)
                    if ignore_healthcheck and getattr(log_obj, "grpc.method", "") == "Check":
                        continue
                    else:
                        logs.append(log_obj)
                curr_idx += 1

        return logs, curr_idx

    def info_log(self, start_idx=0):
        """ return the info logs started from a specific line. """
        lower_name = self.name.lower()
        log_file = self._logdir.joinpath(f"{lower_name}.info.log")
        assert log_file.is_file()

        curr_idx = 0
        logs = []
        with log_file.open() as log_fd:
            while True:
                line = log_fd.readline().strip()
                if not line:
                    break
                if curr_idx >= start_idx:
                    logs.append(line)
                curr_idx += 1

        return logs, curr_idx

    def update_env(self, new_env):
        self._process.update_env(new_env)