""" Define group of classes to operate on the pgsql databases. """
from __future__ import annotations

import os
import pwd
import time
import uuid
import logging
import datetime
import collections

import docker
import psycopg2 as pgsql_conn
from psycopg2 import OperationalError

from . import utils
from . import instance
from . import yaml_file
from . import expose as exp


PgsqlConnInfo = collections.namedtuple("PgsqlConnInfo",
                                       ["username", "password", "hostname", "port"])


class PgsqlServer(instance.Instance):
    """ A wrapper to a pgsql-server instance. """

    def __init__(self, inst_meta, ctx):
        super(PgsqlServer, self).__init__(inst_meta)

        logging.info(f"PgsqlServer InstanceMeta: {inst_meta}")

        self._password = self.meta["password"]
        self._port = int(self.meta["port"])
        self._username = self.meta["username"]

        uid = uuid.uuid4()
        self._docker_cli = docker.from_env()
        self._container = None

        self._container_name = f"pgsql-{self.name}-{uid.hex}"
        self._image = self.meta["image"]

    def __del__(self):
        self.destroy()

    @staticmethod
    def create(meta, ctx):
        pgsqld = PgsqlServer(meta, ctx)
        pgsqld.start()

        return pgsqld

    def create_exposes(self) -> dict[str, exp.Expose]:
        return {}

    def destroy(self):
        self.stop()

    def start(self):
        """ start the pgsql server """
        expired = datetime.datetime.now() + datetime.timedelta(seconds=2*3600)
        expired_time = str(datetime.datetime.timestamp(expired))

        login_user = pwd.getpwuid(os.getuid())[0]
        labels = {
            "port": str(self._port),
            "startby": str(login_user),
            "password": str(self._password),
            "expired": expired_time
        }
        envs = {
            "POSTGRES_USER": str(self._username),
            "POSTGRES_PASSWORD": str(self._password),
            "PGDATA": "/var/lib/postgresql/data"
        }
        # 使用空的 volumes 配置，容器删除时会自动清理关联的 volumes
        volumes = {}

        logging.info(f"start docker command: "
                     f"name:{self._container_name}, "
                     f"image:{self._image}, "
                     f"port:{self._port}, "
                     f"labels:{labels}, "
                     f"envs:{envs}")

        self._container = self._docker_cli.containers.run(
            name=self._container_name,
            image=self._image,
            ports={'5432/tcp': str(self._port)},
            labels=labels, environment=envs,
            volumes=volumes,  # 使用空的 volumes 配置
            detach=True)

        wait_pg_ready("localhost", self._port, "postgres", self._password, "postgres")

    def stop(self):
        """ stop the pgsql server. """
        if not hasattr(self, '_container') or self._container is None:
            return

        try:
            if self._container.status != "exited":
                self._container.stop(timeout=5)
            # 使用 v=True 参数来删除容器时同时删除关联的 volumes
            self._container.remove(v=True)
        except Exception as e:
            # 如果正常删除失败，尝试强制删除
            try:
                self._container.remove(force=True, v=True)
            except Exception:
                # 如果强制删除也失败，记录错误但继续
                print(f"Warning: Failed to remove PostgreSQL container {self._container_name}: {e}")
        finally:
            self._container = None


class PgsqlDatabase(instance.Instance, instance.Resetable):
    """ Pgsql Database instance """

    def __init__(self, inst_meta, ctx):
        super(PgsqlDatabase, self).__init__(inst_meta)

        self._dbname = self.meta["dbname"]

        baseenv = ctx.baseenv
        self._schema_dir = baseenv.cwd.joinpath(self.meta["schema"])

        self._init_dir = None
        if "init" in self.meta:
            self._init_dir = baseenv.cwd.joinpath(self.meta["init"])

        self._test_data_dir = None
        if "testdata" in self.meta:
            self._test_data_dir = baseenv.cwd.joinpath(self.meta["testdata"])

        self._client_yaml_meta = None
        if inst_meta.exposes is not None:
            for _, ex_meta in inst_meta.exposes.items():
                kind = ex_meta["kind"]
                if ex_meta["kind"] == "yaml-file":
                    assert self._client_yaml_meta is None
                    self._client_yaml_meta = ex_meta
                else:
                    assert False, f"unsupportted expose kind {kind}"

        conn = self.meta["pgsqld"]
        self._conn_info = PgsqlConnInfo(username=conn["username"], password=str(conn["password"]),
                                        hostname=conn["hostname"], port=int(conn["port"]))
        cnx = None
        try:
            cnx = pgsql_conn.connect(
                host=self._conn_info.hostname,
                port=self._conn_info.port,
                user=self._conn_info.username,
                password=self._conn_info.password)
            cnx.autocommit = True
            create_db = f"CREATE DATABASE {self._dbname}"
            cursor = cnx.cursor()
            cursor.execute(create_db)
        finally:
            if cnx:
                cnx.close()


        self._execute_sql_files(self._schema_dir)

    @ staticmethod
    def create(meta, ctx):
        return PgsqlDatabase(meta, ctx)

    def new_connection(self, db=None):
        dbname = self._dbname
        if db:
            dbname = db
        return pgsql_conn.connect(
            host=self._conn_info.hostname,
            port=self._conn_info.port,
            user=self._conn_info.username,
            password=self._conn_info.password,
            database=dbname)

    def destroy(self):
        """ destroy will drop the whole database """
        if self._dbname is not None:
            cnx = None
            try:
                cnx = self.new_connection("template1")
                cnx.autocommit = True
                drop_db = f"DROP DATABASE {self._dbname}"
                cursor = cnx.cursor()
                cursor.execute(drop_db)
            finally:
                if cnx:
                    cnx.close()
            self._dbname = None

    def create_exposes(self) -> dict[str, exp.Expose]:
        return {}

    def reset(self, ctx):
        deps: dict[str, set[str]] = {}
        query_sql = """SELECT
                           tc.table_name AS for_table,  -- 子表（包含外键的表）
                           ccu.table_name AS ref_table  -- 父表（被引用的表）
                       FROM
                           information_schema.table_constraints AS tc
                               JOIN information_schema.constraint_column_usage AS ccu
                                    ON tc.constraint_name = ccu.constraint_name
                       WHERE
                           tc.constraint_type = 'FOREIGN KEY';"""
        fk_infos = self.execute(query_sql)
        for fk_info in fk_infos:
            for_table_name, ref_table_name = fk_info
            if ref_table_name not in deps:
                deps[ref_table_name] = set()
            deps[ref_table_name].add(for_table_name)

        query_sql = """SELECT table_name FROM information_schema.tables WHERE table_schema = 'public'"""
        result = self.execute(query_sql)
        remains = []
        for item in result:
            table_names = list(item)
            assert len(table_names) == 1

            remains.append(table_names[0])

        truncated = set()
        while len(remains) > 0:
            new_remains = []
            for table_name in remains:
                ok = True
                if table_name in deps:
                    ref_tables = deps[table_name]
                    diff = ref_tables - truncated
                    if len(diff) > 0:
                        ok = False

                if ok:
                    self.execute(f"DELETE FROM {table_name}", False)

                    truncated.add(table_name)
                else:
                    new_remains.append(table_name)

            remains = new_remains

        # exec init sqls
        if self._init_dir is not None:
            self._execute_sql_files(self._init_dir)

        # prepare test data
        if self._test_data_dir is not None:
            self._execute_sql_files(self._test_data_dir, order_by_name=True)

        # dump client yaml
        if self._client_yaml_meta is not None:
            client_yaml = yaml_file.YamlFile(self._client_yaml_meta, ctx.cwd)
            client_yaml.make()

    def _execute_sql_files(self, folder, max_retries=10, order_by_name=False):
        """ load schema files in folder """
        sql_files = folder.glob("[!.]*.sql")

        if order_by_name:
            sql_files = sorted(sql_files, key=lambda x: x.name)

        cnx = self.new_connection()

        # sometimes there are dependencies between sql files,
        # so, retry the failed sql utils all success.
        remains = [(x, None) for x in sql_files]
        retry = 0
        while len(remains) > 0 and retry <= max_retries:
            retry += 1

            new_remains = []
            for (sql_file, _) in remains:
                with open(sql_file, "r", encoding="utf-8") as sql_fd, \
                        cnx.cursor() as cursor:
                    content = sql_fd.read()

                    # 检查SQL内容是否为空
                    if not content.strip():
                        continue

                    try:
                        cursor.execute(content)
                    except pgsql_conn.errors.DatabaseError as err:
                        # 检查是否是重复键值错误
                        if "duplicate key value violates unique constraint" in str(err):
                            logging.warning(f"Duplicate key constraint violation in {sql_file}, skipping: {err}")
                            # 对于重复键值错误，我们跳过这个文件，不重试
                            continue
                        else:
                            logging.warning(f"Failed to execute SQL file {sql_file}: {err}")
                            new_remains.append((sql_file, err))
                    except pgsql_conn.Error:
                        cnx.close()
                        raise

                    cnx.commit()

            remains = new_remains

        cnx.close()

        if len(remains) > 0:
            sql_file, err = remains[0]
            raise pgsql_conn.DatabaseError(
                f"Failed to execute the SQL in {sql_file}. error: {err}.")

    def execute(self, sql, fetch=True, *args):
        """ execute a sql in the database """
        cnx = None
        result = None
        try:
            cnx = self.new_connection()
            cnx.autocommit = True
            cursor = cnx.cursor()
            cursor.execute(sql, args)
            if fetch:
                result = cursor.fetchall()
            cnx.commit()
        finally:
            if cnx:
                cnx.close()

        return result

    def table(self, table_name):
        """ return a table in this database """
        return PgsqlTable(table_name, self)

    def connection_info(self):
        result = {
            "dbname": self._dbname,
            "hostname": self._conn_info.hostname,
            "port": self._conn_info.port,
            "username": self._conn_info.username,
            "password": self._conn_info.password
        }

        return result


class PgsqlTable:
    """ A table in pgsql database """

    def __init__(self, table_name, db):
        self._db = db
        self._tblname = table_name

    def insert(self, obj: dict):
        """ insert one item into current table """
        keys = list(obj.keys())
        keys_str = ", ".join(keys)

        placeholder = ",".join(["%s"] * len(keys))
        values = []
        for key in keys:
            if isinstance(obj[key], uuid.UUID):
                values.append(obj[key].bytes)
            else:
                values.append(obj[key])

        sql = f"INSERT INTO {self._tblname}({keys_str}) VALUES ({placeholder})"
        self._db.execute(sql, *values)

    def items(self, binary16_to_UUID=True):
        """ return all items in the table """
        sql = f"SELECT * FROM {self._tblname}"
        raw_items = self._db.execute(sql)

        items = []
        for raw_item in raw_items:
            item = utils.dict_to_object(raw_item)

            if binary16_to_UUID:
                for field_name in dir(item):
                    field = getattr(item, field_name)

                    if isinstance(field, bytearray) and len(field) == 16:
                        new_field = uuid.UUID(bytes=bytes(field))
                        setattr(item, field_name, new_field)

            items.append(item)

        return items


def wait_pg_ready(host, port, user, password, dbname, timeout=30):
    start = time.time()
    while True:
        try:
            conn = pgsql_conn.connect(
                host=host,
                port=port,
                user=user,
                password=password,
                dbname=dbname,
                connect_timeout=2
            )
            conn.close()
            return True
        except OperationalError:
            if time.time() - start > timeout:
                raise TimeoutError("PostgreSQL not ready after {} seconds".format(timeout))
            time.sleep(0.5)
