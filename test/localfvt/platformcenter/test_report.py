from urllib.parse import urlencode

import pytest

from test.localfvt.utils import header

QUERY_NAMES = ["cpu_core_num", "mem_size", "gpu_num", "gpu_mem_size"]
QUERY_KINDS = ["total", "used", "sub", "leaf", "used_ratio", "sub_ratio", "leaf_ratio"]


class TestReport:
    @pytest.mark.smoke
    def test_db(self, ctx):
        db = ctx.pgsql_database("ReportdbClient")
        rows = db.execute("select 1")
        assert rows[0][0] == 1

    @pytest.mark.smoke
    def test_scopes(self, ctx):
        path = "/api/v2/report/scopes"
        body = self.get(ctx, path)
        assert len(body.scopes) == 1
        assert body.scopes[0].id > 0
        assert body.scopes[0].status is not None
        assert body.scopes[0].name is not None
        assert body.scopes[0].level is not None
        body = self.get(ctx, path, dict(scope_id=1))
        assert len(body.scopes) == 2
        body = self.get(ctx, path, dict(scope_id=0))
        assert len(body.scopes) == 15
        body = self.get(ctx, path, dict(scope_id=0, q="queue"))
        assert len(body.scopes) == 8
        body = self.get(ctx, "/api/v2/report/scopes/1")
        assert body.scope.id == 1
        assert body.scope.created_at is not None
        assert body.scope.updated_at is not None
        assert body.scope.status is not None
        assert body.scope.code is not None
        assert body.scope.name is not None
        assert body.scope.level is not None
        assert not hasattr(body.scope, "scope_id")
        body = self.get(ctx, "/api/v2/report/scopes/2")
        assert body.scope.scope_id == 1

    @pytest.mark.smoke
    def test_machines(self, ctx):
        path = "/api/v2/report/machines"
        body = self.get(ctx, path)
        assert len(body.machines) == 3
        assert body.machines[0].id > 0
        assert body.machines[0].status is not None
        assert body.machines[0].name is not None
        body = self.get(ctx, path, dict(q="A100"))
        assert len(body.machines) == 2
        body = self.get(ctx, "/api/v2/report/machines/1")
        assert body.machine.id == 1
        assert body.machine.created_at is not None
        assert body.machine.updated_at is not None
        assert body.machine.status is not None
        assert body.machine.code is not None
        assert body.machine.name is not None

    @pytest.mark.smoke
    def test_priorities(self, ctx):
        path = "/api/v2/report/priorities"
        body = self.get(ctx, path)
        assert len(body.priorities) == 3
        assert body.priorities[0].id > 0
        assert body.priorities[0].status is not None
        assert body.priorities[0].name is not None
        body = self.get(ctx, path, dict(q="guaranteed"))
        assert len(body.priorities) == 2
        body = self.get(ctx, "/api/v2/report/priorities/1")
        assert body.priority.id == 1
        assert body.priority.created_at is not None
        assert body.priority.updated_at is not None
        assert body.priority.status is not None
        assert body.priority.code is not None
        assert body.priority.name is not None

    @pytest.mark.smoke
    def test_usages(self, ctx):
        path = "/api/v2/report/usages/latest"
        body = self.get(ctx, path, dict(scope_id=1))
        assert body.usage.created_at == "2025-10-26T01:16:00Z"
        assert body.usage.cpu_core_num == 180
        assert body.usage.mem_size == "50331648000"
        assert body.usage.gpu_num == 12
        assert body.usage.gpu_mem_size == "412316860416"
        assert body.usage.sub_cpu_core_num == 180
        assert body.usage.sub_mem_size == "50331648000"
        assert body.usage.sub_gpu_num == 12
        assert body.usage.sub_gpu_mem_size == "412316860416"
        assert body.usage.sub_cpu_core_ratio == 1
        assert body.usage.sub_mem_ratio == 1
        assert body.usage.sub_gpu_ratio == 1
        assert body.usage.sub_gpu_mem_ratio == 1
        body = self.get(ctx, path, dict(scope_id=1, machine_id=1))
        assert body.usage.created_at == "2025-10-26T01:14:00Z"
        body = self.get(ctx, path, dict(scope_id=1, priority_id=1))
        assert body.usage.created_at == "2025-10-26T01:10:00Z"
        path = "/api/v2/report/usages/history"
        from_time = "2025-10-24T00:00:00Z"
        to_time = "2025-10-25T00:00:00Z"
        for name in QUERY_NAMES:
            for kind in QUERY_KINDS:
                params = {
                    "scope_id": 1,
                    "query": f"{name}-{kind}",
                    "from": from_time,
                    "to": to_time,
                    "interval": 10 * 60,
                }
                body = self.get(ctx, path, params)
                first_usage, last_usage = body.usages[0], body.usages[-1]
                assert len(body.usages) > 0
                assert from_time <= first_usage.created_at
                assert first_usage.created_at < last_usage.created_at
                assert last_usage.created_at <= to_time

    def get(self, ctx, path, params={}, assert_status=True):
        self.start(ctx)
        path = f"{path}?{urlencode(params)}"
        status, _, body = self.client.get(path, headers=self.headers)
        assert status == 200 if assert_status else None
        return body

    def start(self, ctx):
        if hasattr(self, "server"):
            return
        self.server = ctx.grpc_server("PlatformCenter")
        self.server.start()
        self.client = self.server.client(endpoint="restful")
        self.headers = header.get_basic_auth_header("admin", "admin")
        self.headers["In-Management-Mode"] = True
