""" Define class to operate http server. """
import logging
import os
import yaml
import time

from . import process
from . import instance
from . import grpc_server
from . import yaml_file


class HTTPServer(instance.Instance, instance.Startable):
    """ A http server instance """

    def __init__(self, inst_meta, ctx):
        super(HTTPServer, self).__init__(inst_meta)

        # Environment variables
        self._env = self.meta.get("env", {})

        # Exposes
        self._exposes_meta = inst_meta.exposes
        self._expose_client_conf(ctx)

        # Commands
        start_command = inst_meta.commands["start"]
        self._pidfile = None
        cwd = ctx.cwd
        if "mock" in start_command:
            cwd = os.path.dirname(os.path.dirname(__file__))
            self._pidfile = f"{ctx.tmpdir}/{self.name.lower()}.pid"
            start_command["cmds"] = ["python3",
                                     "-m",
                                     f'mock.{start_command["mock"]}',
                                     f'--pid={self._pidfile}']
        self._start_command = start_command

        self._logdir = ctx.logdir
        self._logdir.mkdir(parents=True, exist_ok=True)
        self._process = process.Process(name=self.name,
                                        start=self._start_command,
                                        stop=None,
                                        cwd=cwd,
                                        logdir=self._logdir,
                                        need_logs=True,
                                        shell=True,
                                        env=self._env)  # 添加env参数
        logging.info(f"{self.name}(kind:http-server) will run in {cwd}.")
        if self._env:
            logging.info(f"http-server env variables: {self._env}")

    def _expose_client_conf(self, ctx):
        for _, ex_meta in self._exposes_meta.items():
            if ex_meta["kind"] != "yaml-file":
                continue
            client_yaml = yaml_file.YamlFile(ex_meta, ctx.cwd)
            client_yaml.make()

    def create(meta, ctx):
        return HTTPServer(meta, ctx)

    def create_exposes(self):
        result = {}
        for name, meta in self._exposes_meta.items():
            assert "kind" in meta

            ex_kind = meta["kind"]
            if ex_kind == "http-endpoint":
                endpoint = grpc_server.HttpEndpoint(name, meta, self)
            elif ex_kind == "yaml-file":
                continue
            else:
                assert False, f"unknown expose kind \
                    or this kind is not supported by HTTPServer: {ex_kind}"

            result[name] = endpoint

        return result

    def destroy(self):
        if self._process is not None:
            self._process.stop()

    def client(self, endpoint="default", **kwargs):
        """ return a specific endpoint """
        endpoint = self.expose(
            name=endpoint, cls=grpc_server.HttpEndpoint)
        return endpoint.client(**kwargs)

    def start(self):
        """ start the server """
        self._process.start()
        if self._pidfile:
            self._wait_pid()
        self.wait_ready()

    def _wait_pid(self, interval: float = 0.2, timeout: float = 10):
        start = time.time()
        while True:
            elapsed = time.time() - start
            if elapsed > timeout:
                msg = f"{self.name}'s pidfile is not ready."
                raise TimeoutError(msg)

            if os.path.exists(self._pidfile):
                try:
                    # sometimes the pidfile will not been flush
                    # so need to ignore the exception and retry later.
                    with open(self._pidfile) as f:
                        pid = int(f.read())
                        return pid
                except:
                    pass

            time.sleep(interval)

    @property
    def pid(self):
        assert self._process is not None, \
            f"server {self.name} is not started?"

        return self._wait_pid()

    def stop(self):
        """ stop the server """
        return self._process.stop()
