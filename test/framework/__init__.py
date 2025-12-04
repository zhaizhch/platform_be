""" localfvt framework """

from .instance import InstanceFactory

from .grpc_server import GRpcServer
from .http_server import HTTPServer
from .pgsql_server import PgsqlDatabase, PgsqlServer
from .redis_server import RedisServer
from .mq_server import MqServer
from .minio_server import MinioServer
from .platformctl import PlatformctlCLI

InstanceFactory.register("grpc-server", GRpcServer)
InstanceFactory.register("http-server", HTTPServer)
InstanceFactory.register("pgsql-server", PgsqlServer)
InstanceFactory.register("pgsql-db", PgsqlDatabase)
InstanceFactory.register("redis-server", RedisServer)
InstanceFactory.register("mq-server", MqServer)
InstanceFactory.register("minio-server", MinioServer)
InstanceFactory.register("platformctl-cli", PlatformctlCLI)