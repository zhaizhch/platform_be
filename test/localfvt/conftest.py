""" pytest configuration functions """

import pathlib

import shutil
import pytest

from test.framework import context
from test.localfvt.utils import header


@pytest.fixture(scope='session')
def workroot():
    """ points to the root of the source codes """
    this_file_dir = pathlib.Path(__file__).parent
    yield this_file_dir.joinpath("../..").resolve()


@pytest.fixture(scope='session')
def global_context(workroot, testrun_uid):
    global_context = context.GlobalContext(testrun_uid, workroot)
    yield global_context
    global_context.destroy()


@pytest.fixture(scope='session')
def session_context(global_context):
    """ start a shared context object """
    session = global_context.create_session(baseenv_name="bins")
    yield session
    session.destroy()
    global_context.release_session(session)


@pytest.fixture
def ctx(session_context):
    """ the context of a running case. """
    context = session_context.create_context()
    yield context
    context.destroy()
    session_context.release_context(context)

@pytest.fixture(scope="session")
def platform_auth_headers():
    """提供不同权限的认证头"""
    return {
        "admin": header.get_basic_auth_header("admin", "admin"),
        "guest": header.get_basic_auth_header("guest", "Letmein123"),
        "user1": header.get_basic_auth_header("user1", "password1"),
        # 下列用户与testdata/00-base.sql保持一致
        "testuser-1": header.get_basic_auth_header("testuser-1", "testuser-1"),
        "testuser-2": header.get_basic_auth_header("testuser-2", "testuser-2"),
        "testuser-3": header.get_basic_auth_header("testuser-3", "testuser-3"),
        "testuser-4": header.get_basic_auth_header("testuser-4", "testuser-4"),
        "testuser-5": header.get_basic_auth_header("testuser-5", "testuser-5"),
        "testuser-6": header.get_basic_auth_header("testuser-6", "testuser-6"),
        "testuser-7": header.get_basic_auth_header("testuser-7", "testuser-7"),
        "testuser-8": header.get_basic_auth_header("testuser-8", "testuser-8"),
        "testuser-9": header.get_basic_auth_header("testuser-9", "testuser-9"),
        "testuser-10": header.get_basic_auth_header("testuser-10", "testuser-10"),
    }

@pytest.fixture(scope="session")
def precreated_orgs_and_projects():
    """提供预创建的组织、项目和队列结构 (与testdata/00-base.sql中的组织、项目和队列结构一致, 由LLM自动生成)"""
    return {
        "org1": {
            "id": "a1b2c3d4-e5f6-4890-abcd-ef1234567890",
            "name": "组织1",
            "owner": "testuser-1",
            "members": ["testuser-3", "testuser-4", "testuser-5"],
            "projects": {
                "projectA": {
                    "id": "b2c3d4e5-f6a7-4891-bcde-f23456789012",
                    "name": "项目A",
                    "owner": "testuser-3",
                    "members": ["testuser-4", "testuser-5"],
                    "queues": {
                        "queue111": {
                            "id": "c3d4e5f6-a7b8-4901-cdef-345678901234",
                            "name": "queue111",
                            "users": ["testuser-3", "testuser-4"]
                        },
                        "queue112": {
                            "id": "4d5e6f7a-8b9c-4012-d3e4-f5a6b7c8d9e0",
                            "name": "queue112",
                            "users": ["testuser-4"]
                        }
                    }
                },
                "projectB": {
                    "id": "f6a7b8c9-d0e1-4f23-abcd-ef1234567890",
                    "name": "项目B",
                    "owner": "testuser-4",
                    "members": ["testuser-5", "testuser-6"],
                    "queues": {
                        "queue121": {
                            "id": "5e6f7a8b-9c0d-4123-e4f5-a6b7c8d9e0f1",
                            "name": "queue121",
                            "users": ["testuser-4", "testuser-5"]
                        },
                        "queue122": {
                            "id": "6f7a8b9c-0d1e-4234-f5a6-b7c8d9e0f1a2",
                            "name": "queue122",
                            "users": ["testuser-5"]
                        }
                    }
                }
            }
        },
        "org2": {
            "id": "f0e1d2c3-b4a5-4987-ba9c-d1e2f3a4b5c6",
            "name": "组织2",
            "owner": "testuser-2",
            "members": ["testuser-7", "testuser-8", "testuser-9", "testuser-10"],
            "projects": {
                "projectA": {
                    "id": "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
                    "name": "项目A",
                    "owner": "testuser-7",
                    "members": ["testuser-8", "testuser-9"],
                    "queues": {
                        "queue211": {
                            "id": "7a8b9c0d-1e2f-4345-a6b7-c8d9e0f1a2b3",
                            "name": "queue211",
                            "users": ["testuser-8", "testuser-9"]
                        },
                        "queue212": {
                            "id": "8b9c0d1e-2f3a-4456-b7c8-d9e0f1a2b3c4",
                            "name": "queue212",
                            "users": ["testuser-9"]
                        }
                    }
                },
                "projectB": {
                    "id": "a1b2c3d4-e5f6-4789-b0c1-d2e3f4a5b6c7",
                    "name": "项目B",
                    "owner": "testuser-8",
                    "members": ["testuser-9", "testuser-10"],
                    "queues": {
                        "queue221": {
                            "id": "9c0d1e2f-3a4b-4567-c8d9-e0f1a2b3c4d5",
                            "name": "queue221",
                            "users": ["testuser-9", "testuser-10"]
                        },
                        "queue222": {
                            "id": "0d1e2f3a-4b5c-4678-d9e0-f1a2b3c4d5e6",
                            "name": "queue222",
                            "users": ["testuser-10"]
                        }
                    }
                }
            }
        }
    }


def pytest_runtest_makereport(item: pytest.Item, call: pytest.CallInfo):
    """ capture failures and backup whole environment """

    if call.when == 'call' and (call.excinfo is not None):
        if 'ctx' not in item.funcargs:
            return

        case_ctx = item.funcargs['ctx']
        session_ctx = case_ctx.parent
        global_ctx = session_ctx.parent

        _, class_name, function_name = item.nodeid.split("::")
        folder_name = f"{class_name}.{function_name}"
        backup_folder = global_ctx.cwd.joinpath("fails", folder_name)
        if backup_folder.exists():
            shutil.rmtree(backup_folder)

        case_ctx.backup_failure(backup_folder, item, call)
