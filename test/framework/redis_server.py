""" Define client/server classes to operate redis """
from __future__ import annotations


import os
import pwd
import uuid
import time
import datetime
import collections

import redis
import docker

from . import yaml_file
from . import instance
from . import instance_meta
from . import expose as exp

RedisConnInfo = collections.namedtuple("RedisConnInfo",
                                       ["hostname", "port", "password", "db"])


class RedisServer(instance.Instance, instance.Startable, instance.Resetable):
    """ A wrapper to a redis-server instance. """

    def __init__(self, inst_meta: instance_meta.InstanceMeta):
        super(RedisServer, self).__init__(inst_meta)

        self._docker_cli = docker.from_env()

        self._password = self.meta["password"]

        self._container = None

        uid = uuid.uuid4()

        self._port = int(self.meta["port"])
        self._container_name = f"redis-{self.name}-{uid.hex}"

        self._image = self.meta["image"]

        exposes = self.meta.get("exposes")
        self._client_yaml_meta = None
        if exposes is not None:
            for _, ex_meta in exposes.items():
                kind = ex_meta["kind"]
                if ex_meta["kind"] == "yaml-file":
                    assert self._client_yaml_meta is None
                    self._client_yaml_meta = ex_meta
                else:
                    assert False, f"unsupportted expose kind {kind}"

    def __del__(self):
        self.stop()

    def destroy(self):
        self.stop()

    @staticmethod
    def create(meta, ctx):
        inst = RedisServer(meta)
        inst.start()

        return inst

    def start(self):
        """ start the redis server """

        expired = datetime.datetime.now() + datetime.timedelta(seconds=2*3600)
        expired_time = str(datetime.datetime.timestamp(expired))

        login_user = pwd.getpwuid(os.getuid())[0]
        labels = {
            "port": str(self._port),
            "startby": login_user,
            "password": self._password,
            "expired": expired_time
        }

        envs = {
            "REDIS_PASSWORD": str(self._password)
        }

        self._container = self._docker_cli.containers.run(
            name=self._container_name,
            command=["redis-server",
                     "--requirepass", str(self._password),
                     "--protected-mode", "no"],
            image=self._image,
            ports={'6379/tcp': self._port},
            labels=labels, environment=envs,
            detach=True)

        ready = False
        conn = self.connect_info()
        client = redis.Redis(host=conn.hostname,
                             port=conn.port,
                             db=conn.db,
                             password=conn.password)
        while not ready:
            try:
                ready = client.execute_command("PING")
            except redis.exceptions.ConnectionError:
                ready = False
                time.sleep(0.2)

    def stop(self):
        """ stop the mysql server. """
        if self._container is None:
            return

        if self._container.status != "exited":
            self._container.stop(timeout=5)
        self._container.remove()

        self._container = None

    def create_exposes(self) -> dict[str, exp.Expose]:
        return {}

    def connect_info(self, db=0):
        """ return the connection info """
        return RedisConnInfo(hostname="localhost",
                             port=self._port,
                             password=self._password,
                             db=db)

    def client(self, db=0):
        return RedisClient(self.connect_info(db))

    def reset(self, ctx):
        client = self.client()
        client.clear()

        # dump client yaml
        if self._client_yaml_meta is not None:
            client_yaml = yaml_file.YamlFile(self._client_yaml_meta, ctx.cwd)
            client_yaml.make()


class RedisClient:

    def __init__(self, conn_info: RedisConnInfo):
        self._conn_info = conn_info

        self._redis = redis.Redis(host=self._conn_info.hostname,
                                  port=self._conn_info.port,
                                  db=self._conn_info.db,
                                  password=self._conn_info.password)

    def clear(self):
        succ = self._redis.execute_command("FLUSHALL")
        assert succ

    def set(self, k, v) -> bool:
        """ set a (k, v) into redis """
        return self._redis.set(k, v)

    def set_ttl(self, k, v, ttl) -> bool:
        """ set a (k, v, ttl) into redis """
        return self._redis.set(k, v, ttl)

    def get(self, k) -> any:
        return self._redis.get(k)
