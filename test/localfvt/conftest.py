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
        "user1": header.get_basic_auth_header("user1", "password1")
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
