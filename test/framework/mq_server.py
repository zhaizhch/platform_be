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

        logging.info(f"Starting RabbitMQ container: {self._container_name}")
        logging.info(f"Image: {self._image}")
        logging.info(f"Ports: AMQP={self._port}, Management={self._management_port}")

        # Check if image exists locally, if not, pull it
        try:
            logging.info(f"Checking for image: {self._image}")
            self._docker_cli.images.get(self._image)
            logging.info(f"Image {self._image} found locally")
        except docker.errors.ImageNotFound:
            logging.info(f"Image {self._image} not found locally, pulling...")
            try:
                # Pull the image with progress tracking
                for line in self._docker_cli.api.pull(self._image, stream=True, decode=True):
                    if 'status' in line:
                        logging.info(f"Pulling image {self._image}: {line['status']}")
                        if 'progress' in line:
                            logging.info(f"Progress: {line['progress']}")
                logging.info(f"Image {self._image} pulled successfully")
            except Exception as e:
                logging.error(f"Failed to pull image {self._image}: {e}")
                raise Exception(f"Failed to pull RabbitMQ image: {e}")
        except Exception as e:
            logging.error(f"Error checking for image {self._image}: {e}")
            # Try to pull the image anyway
            try:
                logging.info(f"Attempting to pull image {self._image}...")
                for line in self._docker_cli.api.pull(self._image, stream=True, decode=True):
                    if 'status' in line:
                        logging.info(f"Pulling image {self._image}: {line['status']}")
                        if 'progress' in line:
                            logging.info(f"Progress: {line['progress']}")
                logging.info(f"Image {self._image} pulled successfully")
            except Exception as pull_error:
                logging.error(f"Failed to pull image {self._image}: {pull_error}")
                raise Exception(f"Failed to pull RabbitMQ image: {pull_error}")

        logging.info(f"Starting RabbitMQ container: {self._container_name}")
        try:
            self._container = self._docker_cli.containers.run(
                name=self._container_name,
                image=self._image,
                ports={'5672/tcp': self._port, '15672/tcp': self._management_port},
                labels=labels, environment=envs,
                # 使用 tmpfs 来覆盖镜像默认的 volumes，避免创建持久化卷
                tmpfs={'/var/lib/rabbitmq': ''},  # RabbitMQ 数据目录
                detach=True)
            logging.info(f"RabbitMQ container started: {self._container.id}")
        except Exception as e:
            logging.error(f"Failed to start RabbitMQ container: {e}")
            raise Exception(f"Failed to start RabbitMQ container: {e}")

        # Check container status periodically for early failure detection
        max_startup_retries = 30  # Check container status for up to 30 seconds
        startup_retry_count = 0
        container_running = False
        
        logging.info("Checking container status...")
        while not container_running and startup_retry_count < max_startup_retries:
            try:
                container_info = self._docker_cli.containers.get(self._container_name)
                status = container_info.status
                logging.info(f"Container status: {status} (check {startup_retry_count + 1}/{max_startup_retries})")
                
                if status == "running":
                    container_running = True
                    logging.info("Container is running")
                elif status == "exited":
                    # Container has exited, get logs for debugging
                    logs = container_info.logs().decode('utf-8')
                    logging.error(f"Container has exited. Logs: {logs}")
                    raise Exception("RabbitMQ container exited unexpectedly")
            except Exception as e:
                logging.error(f"Error checking container status: {e}")
                
            if not container_running:
                startup_retry_count += 1
                time.sleep(1)
        
        if not container_running:
            try:
                container_info = self._docker_cli.containers.get(self._container_name)
                logs = container_info.logs().decode('utf-8')
                logging.error(f"Container failed to enter running state. Current status: {container_info.status}. Logs: {logs}")
            except Exception as e:
                logging.error(f"Failed to get container info: {e}")
            raise Exception("RabbitMQ container failed to start within timeout")

        # Wait for RabbitMQ to be ready
        ready = False
        conn = self.connect_info()
        retry_count = 0
        # Reduce max retries to fit within test framework timeout (150 seconds)
        max_retries = 60  # Allow up to 120 seconds (60 * 2)
        
        logging.info("Waiting for RabbitMQ to be ready...")
        logging.info(f"Max wait time: {max_retries * 2} seconds")
        
        while not ready and retry_count < max_retries:
            try:
                # Try to connect to RabbitMQ management API
                import requests
                logging.debug(f"Attempting to connect to RabbitMQ management API (attempt {retry_count + 1})")
                response = requests.get(
                    f"http://{conn.hostname}:{conn.management_port}/api/overview",
                    auth=(conn.username, conn.password),
                    timeout=5  # Reduced timeout to 5 seconds
                )
                if response.status_code == 200:
                    ready = True
                    logging.info("RabbitMQ management API is ready!")
                else:
                    logging.debug(f"Management API returned status {response.status_code}")
            except ImportError:
                # If requests is not available, fallback to a simple socket check
                import socket
                logging.debug(f"Attempting socket connection to AMQP port (attempt {retry_count + 1})")
                sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
                sock.settimeout(5)  # Reduced timeout to 5 seconds
                try:
                    result = sock.connect_ex((conn.hostname, conn.port))
                    if result == 0:
                        ready = True
                        logging.info("RabbitMQ AMQP port is ready!")
                except socket.error as e:
                    logging.debug(f"Socket connection failed: {e}")
                finally:
                    sock.close()
            except Exception as e:
                logging.debug(f"RabbitMQ not ready yet (attempt {retry_count + 1}/{max_retries}): {e}")
            
            # Check container status during wait period
            if not ready and retry_count % 5 == 0:  # Check every 10 seconds
                try:
                    container_info = self._docker_cli.containers.get(self._container_name)
                    status = container_info.status
                    logging.info(f"Container status during wait: {status}")
                    if status != "running":
                        logs = container_info.logs().decode('utf-8')
                        logging.error(f"Container is not running. Current status: {status}. Logs: {logs}")
                        raise Exception(f"RabbitMQ container is not running (status: {status})")
                except Exception as e:
                    logging.error(f"Error checking container status during wait: {e}")
            
            if not ready:
                retry_count += 1
                time.sleep(2)  # Wait 2 seconds between attempts

        if not ready:
            # Log container status for debugging
            try:
                container_info = self._docker_cli.containers.get(self._container_name)
                logging.error(f"Container status: {container_info.status}")
                logs = container_info.logs().decode('utf-8')
                logging.error(f"Container logs: {logs}")
            except Exception as e:
                logging.error(f"Failed to get container info: {e}")
            
            raise Exception("RabbitMQ server failed to start within timeout")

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