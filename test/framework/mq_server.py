""" Define client/server classes to operate RabbitMQ """
from __future__ import annotations

import os
import pwd
import uuid
import time
import datetime
import collections
import logging

import docker

from . import yaml_file
from . import instance
from . import instance_meta
from . import expose as exp

MqConnInfo = collections.namedtuple("MqConnInfo",
                                    ["hostname", "port", "management_port", "username", "password"])


class MqServer(instance.Instance, instance.Startable, instance.Resetable):
    """ A wrapper to a RabbitMQ-server instance. """

    def __init__(self, inst_meta: instance_meta.InstanceMeta):
        super(MqServer, self).__init__(inst_meta)

        self._docker_cli = docker.from_env()

        self._username = self.meta["username"]
        self._password = self.meta["password"]

        self._container = None

        uid = uuid.uuid4()

        self._port = int(self.meta["port"])
        self._management_port = int(self.meta["managementPort"])
        self._container_name = f"rabbitmq-{self.name}-{uid.hex}"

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
        inst = MqServer(meta)
        inst.start()

        return inst

    def start(self):
        """ start the RabbitMQ server """

        labels, envs = self._build_labels_and_envs()

        logging.info(f"Starting RabbitMQ container: {self._container_name}")
        logging.info(f"Image: {self._image}")
        logging.info(f"Ports: AMQP={self._port}, Management={self._management_port}")

        self._ensure_image()

        max_attempts = 3
        for attempt in range(1, max_attempts + 1):
            logging.info(f"Startup attempt {attempt}/{max_attempts}")
            self._remove_existing_container()
            self._run_container(labels, envs)

            if not self._stabilize_container(seconds=5):
                continue

            if not self._wait_running(timeout_seconds=30):
                continue

            if self._wait_ready(labels, envs, allow_one_restart=True):
                return

        raise Exception("RabbitMQ server failed to start after retries")

    def _build_labels_and_envs(self):
        expired = datetime.datetime.now() + datetime.timedelta(seconds=2*3600)
        expired_time = str(datetime.datetime.timestamp(expired))
        login_user = pwd.getpwuid(os.getuid())[0]
        labels = {
            "port": str(self._port),
            "managementPort": str(self._management_port),
            "startby": login_user,
            "username": self._username,
            "password": self._password,
            "expired": expired_time
        }
        envs = {
            "RABBITMQ_DEFAULT_USER": str(self._username),
            "RABBITMQ_DEFAULT_PASS": str(self._password)
        }
        return labels, envs

    def _ensure_image(self):
        try:
            logging.info(f"Checking for image: {self._image}")
            self._docker_cli.images.get(self._image)
            logging.info(f"Image {self._image} found locally")
            return
        except docker.errors.ImageNotFound:
            logging.info(f"Image {self._image} not found locally, pulling...")
        except Exception as e:
            logging.warning(f"Error checking image locally ({e}), will try pulling anyway")

        try:
            for line in self._docker_cli.api.pull(self._image, stream=True, decode=True):
                if 'status' in line:
                    logging.info(f"Pulling image {self._image}: {line['status']}")
                    if 'progress' in line:
                        logging.info(f"Progress: {line['progress']}")
            logging.info(f"Image {self._image} pulled successfully")
        except Exception as e:
            raise Exception(f"Failed to pull RabbitMQ image: {e}")

    def _remove_existing_container(self):
        try:
            existing = self._docker_cli.containers.get(self._container_name)
        except Exception:
            existing = None
        if existing is not None:
            try:
                logging.info("Removing existing container before start")
                existing.remove(force=True, v=True)
            except Exception as e:
                logging.warning(f"Failed to remove existing container: {e}")

    def _run_container(self, labels, envs):
        try:
            self._container = self._docker_cli.containers.run(
                name=self._container_name,
                image=self._image,
                ports={'5672/tcp': self._port, '15672/tcp': self._management_port},
                labels=labels, environment=envs,
                tmpfs={'/var/lib/rabbitmq': ''},
                detach=True,
                restart_policy={"Name": "on-failure", "MaximumRetryCount": 3}
            )
            logging.info(f"RabbitMQ container started: {self._container.id}")
        except Exception as e:
            raise Exception(f"Failed to start RabbitMQ container: {e}")

    def _stabilize_container(self, seconds: int) -> bool:
        logging.info(f"Stabilization check for {seconds}s after start")
        for _ in range(seconds):
            try:
                info = self._docker_cli.containers.get(self._container_name)
                if info.status == "exited":
                    logs = info.logs().decode('utf-8')
                    logging.error(f"Container exited during stabilization. Logs: {logs}")
                    try:
                        info.remove(force=True, v=True)
                    except Exception:
                        pass
                    return False
            except Exception as e:
                logging.warning(f"Error during stabilization status check: {e}")
            time.sleep(1)
        return True

    def _wait_running(self, timeout_seconds: int) -> bool:
        logging.info("Checking container status...")
        start = time.time()
        while time.time() - start < timeout_seconds:
            try:
                container_info = self._docker_cli.containers.get(self._container_name)
                status = container_info.status
                logging.info(f"Container status: {status}")
                if status == "running":
                    logging.info("Container is running")
                    return True
                if status == "exited":
                    logs = container_info.logs().decode('utf-8')
                    logging.error(f"Container has exited. Logs: {logs}")
                    return False
            except Exception as e:
                logging.error(f"Error checking container status: {e}")
            time.sleep(1)
        logging.error("Container failed to enter running state within timeout")
        try:
            container_info = self._docker_cli.containers.get(self._container_name)
            logs = container_info.logs().decode('utf-8')
            logging.error(f"Final container status: {container_info.status}. Logs: {logs}")
        except Exception:
            pass
        return False

    def _wait_ready(self, labels, envs, allow_one_restart: bool) -> bool:
        logging.info("Waiting for RabbitMQ to be ready...")
        conn = self.connect_info()
        retry_count = 0
        max_retries = 60
        restarted = False
        while retry_count < max_retries:
            try:
                import requests
                response = requests.get(
                    f"http://{conn.hostname}:{conn.management_port}/api/overview",
                    auth=(conn.username, conn.password),
                    timeout=5
                )
                if response.status_code == 200:
                    logging.info("RabbitMQ management API is ready!")
                    return True
            except ImportError:
                import socket
                sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
                sock.settimeout(5)
                try:
                    if sock.connect_ex((conn.hostname, conn.port)) == 0:
                        logging.info("RabbitMQ AMQP port is ready!")
                        return True
                finally:
                    sock.close()
            except Exception as e:
                logging.debug(f"RabbitMQ not ready yet: {e}")

            # Every 10 seconds check container state and optionally one-time restart
            if retry_count % 5 == 0:
                try:
                    info = self._docker_cli.containers.get(self._container_name)
                    if info.status != "running":
                        logs = info.logs().decode('utf-8')
                        logging.error(f"Container is not running during readiness (status={info.status}). Logs: {logs}")
                        if allow_one_restart and not restarted:
                            restarted = True
                            try:
                                info.remove(force=True, v=True)
                            except Exception:
                                pass
                            self._run_container(labels, envs)
                            time.sleep(2)
                except Exception as e:
                    logging.error(f"Error checking container status during readiness: {e}")

            retry_count += 1
            time.sleep(2)

        try:
            info = self._docker_cli.containers.get(self._container_name)
            logging.error(f"Container status at readiness timeout: {info.status}")
            logs = info.logs().decode('utf-8')
            logging.error(f"Container logs: {logs}")
        except Exception:
            pass
        return False

    def stop(self):
        """ stop the RabbitMQ server. """
        if self._container is None:
            return

        try:
            if self._container.status != "exited":
                logging.info(f"Stopping RabbitMQ container: {self._container_name}")
                self._container.stop(timeout=30)  # Reduced timeout to 30 seconds
            logging.info(f"Removing RabbitMQ container: {self._container_name}")
            # 使用 v=True 参数来删除容器时同时删除关联的 volumes
            self._container.remove(v=True)
        except Exception as e:
            # 如果正常删除失败，尝试强制删除
            try:
                logging.warning(f"Normal removal failed, trying force removal: {e}")
                self._container.remove(force=True, v=True)
            except Exception as force_error:
                # 如果强制删除也失败，记录错误但继续
                logging.error(f"Failed to remove RabbitMQ container {self._container_name}: {force_error}")
        finally:
            self._container = None

    def create_exposes(self) -> dict[str, exp.Expose]:
        return {}

    def connect_info(self):
        """ return the connection info """
        return MqConnInfo(hostname="localhost",
                          port=self._port,
                          management_port=self._management_port,
                          username=self._username,
                          password=self._password)

    def reset(self, ctx):
        # For RabbitMQ, we don't need to clear data like Redis
        # but we can re-export the client configuration
        
        # dump client yaml
        if self._client_yaml_meta is not None:
            client_yaml = yaml_file.YamlFile(self._client_yaml_meta, ctx.cwd)
            client_yaml.make()