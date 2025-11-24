""" Define client/server classes to operate Minio """
from __future__ import annotations

import collections
import docker
import uuid
import pwd
import os
import logging
import datetime

import io
from minio import Minio
import requests

from . import instance
from . import yaml_file
from . import instance_meta
from . import expose as exp

MinioConnInfo = collections.namedtuple("MinioConnInfo",
                                    ["hostname", "port", "console_port", "username", "password"])

class MinioServer(instance.Instance, instance.Startable, instance.Resetable):
    """ A wrapper to a Minio-server instance. """

    def __init__(self, inst_meta: instance_meta.InstanceMeta):
        super(MinioServer, self).__init__(inst_meta)

        self._docker_cli = docker.from_env()

        uid = uuid.uuid4()
        self._container = None
        self._image = self.meta["image"]
        self._port = int(self.meta["port"])
        self._username = self.meta["username"]
        self._password = self.meta["password"]
        self._console_port = int(self.meta["consolePort"])
        self._container_name = f"minio-{self.name}-{uid.hex}"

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
        inst = MinioServer(meta)
        inst.start()

        return inst

    def start(self):
        """ start the minio server """
        expired = datetime.datetime.now() + datetime.timedelta(seconds=2*3600)
        expired_time = str(datetime.datetime.timestamp(expired))

        login_user = pwd.getpwuid(os.getuid())[0]
        labels = {
            "port": str(self._port),
            "consolePort": str(self._console_port),
            "startby": login_user,
            "username": self._username,
            "password": self._password,
            "expired": expired_time
        }

        print(self.meta)
        envs = {
            "MINIO_PROMETHEUS_AUTH_TYPE": "public",
            "MINIO_ROOT_USER": str(self.meta["username"]),
            "MINIO_ROOT_PASSWORD": str(self.meta["password"]),
        }
        logging.info(f"Starting Minio container: {self._container_name}")
        logging.info(f"Image: {self._image}")
        logging.info(f"Ports: Minio apiPort={self._port}, Console port={self._console_port}")

        try:
            self._container = self._docker_cli.containers.run(
                image=self._image,
                name=self._container_name,
                # remove=True,  # 容器停止后自动删除
                ports={'9000/tcp': self._port, '9090/tcp': self._console_port},
                tmpfs={'/data': 'size=128m'},  # 128MB内存临时存储
                labels=labels, environment=envs, detach=True,
                command='server /data --address ":9000" --console-address ":9090"')

            logging.info(f"Minio container started: {self._container.id}")
        except Exception as e:
            logging.error(f"Failed to start Minio container: {e}")
            raise Exception(f"Failed to start Minio container: {e}")

        minio_health_check("localhost", self._port, self._username, self._password)

    def stop(self):
        """ stop the minio server. """
        if self._container is None:
            return

        if self._container.status != "exited":
            self._container.stop(timeout=30)
        self._container.remove(v=True)
        self._container = None

    def create_exposes(self) -> dict[str, exp.Expose]:
        return {}

    def connect_info(self):
        """ return the connection info """
        return MinioConnInfo(hostname="localhost",
                             port=self._port,
                             username=self._username,
                             password=self._password,
                             console_port=self._console_port)

    def reset(self, ctx):
        # dump client yaml
        if self._client_yaml_meta is not None:
            client_yaml = yaml_file.YamlFile(self._client_yaml_meta, ctx.cwd)
            client_yaml.make()

    def create_test_data(self, test_bucket, test_file, test_data):
        # create test bucket and test object file
        client = Minio(f"127.0.0.1:{self._port}", self.meta["username"], self.meta["password"], secure=False)
        client.put_object(
            test_bucket,
            test_file,
            data=io.BytesIO(test_data),
            length=len(test_data),
            content_type="text/plain"
        )
        print(f"minio 测试数据上传成功: 127.0.0.1:{self._port},{self.meta}")

def minio_health_check(host, port, user, password, timeout=30):
    try:
        url = f"http://{host}:{port}/minio/health/live"
        response = requests.get(url, auth=(user, password), timeout=5)
        return response.status_code == 200
    except Exception as e:
        print(f"MinIO 健康检查失败: {url} : {e}")
        return False