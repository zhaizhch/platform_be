"""FaultToleranceService 端到端测试。

覆盖以下场景：
  1. ReportNodeFault（仅 gRPC，无 HTTP 上报）：
     - 正常上报 → success=True + record_id；
     - 入参非法 → gRPC 校验错误；
     - 同 (node_name, fault_type) 连续多次上报均成功落库；
     - remediation_scope 必填（GPU_ONLY / NODE_WIDE）。
  2. ListNodeFaultRecords（REST / gRPC）：
     - 按 node_name / fault_type / status 过滤；
     - 列表项携带 remediation_scope（与上报一致）；
     - 分页参数生效，total 与 records 长度自洽。
  3. ListJobFaultToleranceActions：
     - REST GET / gRPC 空列表可用；
     - 可选 fault_type / fault_level 过滤仍返回 200（无动作时为空）。

依赖：
  - 平台中心 PlatformCenter 提供 gRPC 与 REST 入口；
  - JobManagerServer 以 fake-k8s-client=true 启动。
"""

import time
import uuid

import grpc
import pytest
from grpc import StatusCode

from test.localfvt.utils.service_utils import wait_for_services


FAULT_TYPE_GPU_XID = "GPU_XID_ERROR"
FAULT_TYPE_GPU_ECC = "GPU_ECC_ERROR"
FAULT_TYPE_NODE_DOWN = "NODE_DOWN"
FAULT_LEVEL_WARNING = "FAULT_LEVEL_WARNING"
FAULT_LEVEL_FATAL = "FAULT_LEVEL_FATAL"
STATUS_PENDING = "FAULT_RECORD_STATUS_PENDING"
# grpc-gateway 对 proto enum 的 JSON 一般为符号名
REMEDIATION_SCOPE_GPU_ONLY = "FAULT_REMEDIATION_SCOPE_GPU_ONLY"
REMEDIATION_SCOPE_NODE_WIDE = "FAULT_REMEDIATION_SCOPE_NODE_WIDE"

LIST_PATH = "/api/v2/faulttolerance/records"
JOB_ACTIONS_PATH = "/api/v2/faulttolerance/jobs/{job_id}/actions"


def _random_node(prefix: str = "fvt-node") -> str:
    return f"{prefix}-{uuid.uuid4().hex[:8]}"


def _ft_pb():
    import aipilot.v2.platformcenter.faulttolerance.fault_tolerance_pb2 as ft_pb2
    import aipilot.v2.common.header_pb2 as header_pb2

    return ft_pb2, header_pb2


def _ft_grpc_client(platformcenter):
    return platformcenter.client(endpoint="grpc", service="FaultToleranceService")


def _ft_admin_header(platform_auth_headers):
    _, header_pb2 = _ft_pb()
    admin_token = platform_auth_headers["admin"]["Authorization"]
    return header_pb2.Header(token=admin_token, user=header_pb2.User(id=1))


def _report_req(
    header,
    node_name,
    *,
    fault_type=None,
    fault_level=None,
    remediation_scope=None,
    timestamp_ns=None,
    detail="fvt-autogen detail",
):
    ft_pb2, _ = _ft_pb()
    if fault_type is None:
        fault_type = FAULT_TYPE_GPU_XID
    if fault_level is None:
        fault_level = FAULT_LEVEL_FATAL
    if remediation_scope is None:
        remediation_scope = ft_pb2.FAULT_REMEDIATION_SCOPE_GPU_ONLY
    if timestamp_ns is None:
        timestamp_ns = time.time_ns()
    return ft_pb2.NodeFaultRequest(
        header=header,
        node_name=node_name,
        fault_type=fault_type,
        fault_level=fault_level,
        remediation_scope=remediation_scope,
        timestamp=timestamp_ns,
        detail_message=detail,
    )


def _start_stack(ctx):
    platformcenter = ctx.grpc_server("PlatformCenter")
    platformcenter.start()
    jobmanager = ctx.grpc_server("JobManagerServer")
    jobmanager.start()
    wait_for_services(platformcenter, jobmanager)
    return platformcenter, jobmanager


def _record_scope_str(rec):
    """REST 反序列化可能为 remediation_scope 或 remediationScope，兼容读取。"""
    return getattr(rec, "remediation_scope", None) or getattr(rec, "remediationScope", None)


class TestFaultToleranceReport:
    """ReportNodeFault 仅 gRPC 上报。"""

    @pytest.mark.smoke
    def test_report_node_fault_success(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        gc = _ft_grpc_client(platformcenter)
        hdr = _ft_admin_header(platform_auth_headers)
        node_name = _random_node()
        r = gc.ReportNodeFault(_report_req(hdr, node_name))
        assert r.success is True, f"expected success, got={r}"
        assert r.record_id, f"record_id missing, got={r}"
        print(f"[report-ok] node={node_name}, record_id={r.record_id}")

    @pytest.mark.smoke
    def test_report_node_fault_invalid_args(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        gc = _ft_grpc_client(platformcenter)
        hdr = _ft_admin_header(platform_auth_headers)
        ft_pb2, _ = _ft_pb()

        with pytest.raises(grpc.RpcError) as exc:
            gc.ReportNodeFault(_report_req(hdr, ""))
        assert exc.value.code() == StatusCode.INVALID_ARGUMENT, exc.value

        with pytest.raises(grpc.RpcError) as exc:
            gc.ReportNodeFault(_report_req(hdr, _random_node(), fault_type=""))
        assert exc.value.code() == StatusCode.INVALID_ARGUMENT, exc.value

        with pytest.raises(grpc.RpcError) as exc:
            gc.ReportNodeFault(
                _report_req(
                    hdr,
                    _random_node(),
                    remediation_scope=ft_pb2.FAULT_REMEDIATION_SCOPE_UNSPECIFIED,
                )
            )
        assert exc.value.code() == StatusCode.INVALID_ARGUMENT, exc.value

        with pytest.raises(grpc.RpcError) as exc:
            gc.ReportNodeFault(_report_req(hdr, _random_node(), timestamp_ns=0))
        assert exc.value.code() == StatusCode.INVALID_ARGUMENT, exc.value

    @pytest.mark.smoke
    def test_report_same_key_twice_creates_two_records(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        gc = _ft_grpc_client(platformcenter)
        hdr = _ft_admin_header(platform_auth_headers)
        node_name = _random_node()

        first = gc.ReportNodeFault(_report_req(hdr, node_name))
        assert first.success and first.record_id
        second = gc.ReportNodeFault(_report_req(hdr, node_name))
        assert second.success and second.record_id
        assert second.record_id != first.record_id
        print(f"[no-dedup-ok] node={node_name}, first={first.record_id}, second={second.record_id}")


class TestFaultToleranceList:
    """ListNodeFaultRecords 经 REST 查询 + 上报数据经 gRPC 注入。"""

    @pytest.mark.smoke
    def test_list_by_node_and_filters(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        rest = platformcenter.client(endpoint="restful")
        auth = platform_auth_headers["admin"]
        gc = _ft_grpc_client(platformcenter)
        hdr = _ft_admin_header(platform_auth_headers)

        ft_pb2, _ = _ft_pb()
        nodes = [_random_node("fvt-list") for _ in range(3)]
        combos = [
            (nodes[0], FAULT_TYPE_GPU_XID, FAULT_LEVEL_WARNING, ft_pb2.FAULT_REMEDIATION_SCOPE_GPU_ONLY),
            (nodes[1], FAULT_TYPE_GPU_XID, FAULT_LEVEL_FATAL, ft_pb2.FAULT_REMEDIATION_SCOPE_GPU_ONLY),
            (nodes[2], FAULT_TYPE_NODE_DOWN, FAULT_LEVEL_FATAL, ft_pb2.FAULT_REMEDIATION_SCOPE_NODE_WIDE),
        ]
        created_ids = []
        for n, t, lvl, rs in combos:
            r = gc.ReportNodeFault(
                _report_req(
                    hdr,
                    n,
                    fault_type=t,
                    fault_level=lvl,
                    remediation_scope=rs,
                )
            )
            assert r.success, f"seed report failed: {r}"
            created_ids.append(r.record_id)

        q = f"?node_name={nodes[1]}&paging.page=1&paging.page_size=20"
        status, _, res = rest.get(LIST_PATH + q, headers=auth)
        assert status == 200, f"{status}, {res}"
        records = getattr(res, "records", []) or []
        assert len(records) == 1, f"expect 1 record for node {nodes[1]}, got {res}"
        assert records[0].node_name == nodes[1]
        assert records[0].fault_type == FAULT_TYPE_GPU_XID
        assert records[0].id == created_ids[1]
        assert _record_scope_str(records[0]) == REMEDIATION_SCOPE_GPU_ONLY

        q = f"?node_name={nodes[2]}&paging.page=1&paging.page_size=20"
        status, _, res = rest.get(LIST_PATH + q, headers=auth)
        assert status == 200, f"{status}, {res}"
        records = getattr(res, "records", []) or []
        assert len(records) == 1
        assert _record_scope_str(records[0]) == REMEDIATION_SCOPE_NODE_WIDE

        q = f"?fault_type={FAULT_TYPE_GPU_XID}&paging.page=1&paging.page_size=50"
        status, _, res = rest.get(LIST_PATH + q, headers=auth)
        assert status == 200
        records = getattr(res, "records", []) or []
        hit_nodes = {r.node_name for r in records}
        assert nodes[0] in hit_nodes and nodes[1] in hit_nodes, f"hit_nodes={hit_nodes}"
        assert nodes[2] not in hit_nodes, f"unexpected node {nodes[2]} in {hit_nodes}"
        assert all(r.fault_type == FAULT_TYPE_GPU_XID for r in records)

        q = f"?status={STATUS_PENDING}&paging.page=1&paging.page_size=50"
        status, _, res = rest.get(LIST_PATH + q, headers=auth)
        assert status == 200
        records = getattr(res, "records", []) or []
        got_ids = {r.id for r in records}
        assert set(created_ids).issubset(got_ids), f"created={created_ids}, got={got_ids}"

    @pytest.mark.smoke
    def test_list_paging(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        rest = platformcenter.client(endpoint="restful")
        auth = platform_auth_headers["admin"]
        gc = _ft_grpc_client(platformcenter)
        hdr = _ft_admin_header(platform_auth_headers)

        batch_tag = f"fvt-paging-{uuid.uuid4().hex[:6]}"
        created_ids = set()
        for _ in range(3):
            r = gc.ReportNodeFault(
                _report_req(hdr, _random_node("fvt-pg"), detail=batch_tag)
            )
            assert r.success, f"{r}"
            created_ids.add(r.record_id)

        q = "?paging.page=1&paging.page_size=1"
        status, _, res = rest.get(LIST_PATH + q, headers=auth)
        assert status == 200, f"{status}, {res}"
        records = getattr(res, "records", []) or []
        assert len(records) == 1, f"page_size=1 应只返回 1 条, got={res}"
        paging = getattr(res, "paging", None)
        assert paging is not None
        assert int(paging.total) >= 3, f"total={paging.total}, expected>=3"


class TestFaultToleranceGrpcList:
    """gRPC 查询列表（与 REST 二选一或互补）。"""

    @pytest.mark.smoke
    def test_grpc_list_after_report(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        gc = _ft_grpc_client(platformcenter)
        hdr = _ft_admin_header(platform_auth_headers)
        import aipilot.v2.common.paging_pb2 as paging_pb2
        import aipilot.v2.platformcenter.faulttolerance.fault_tolerance_pb2 as ft_pb2

        node_name = _random_node("fvt-grpc-list")
        report_resp = gc.ReportNodeFault(
            _report_req(
                hdr,
                node_name,
                fault_type=FAULT_TYPE_GPU_ECC,
                remediation_scope=ft_pb2.FAULT_REMEDIATION_SCOPE_GPU_ONLY,
            )
        )
        assert report_resp.success and report_resp.record_id

        list_req = ft_pb2.ListNodeFaultRecordsRequest(
            header=hdr,
            paging=paging_pb2.PagingRequest(page=1, page_size=10),
            node_name=node_name,
        )
        list_resp = gc.ListNodeFaultRecords(list_req)
        assert len(list_resp.records) == 1, list_resp
        got = list_resp.records[0]
        assert got.id == report_resp.record_id
        assert got.fault_type == FAULT_TYPE_GPU_ECC
        assert got.remediation_scope == ft_pb2.FAULT_REMEDIATION_SCOPE_GPU_ONLY
        assert got.status == ft_pb2.FAULT_RECORD_STATUS_PENDING


class TestFaultToleranceJobQueries:
    """Job 维度查询：actions（REST + gRPC）。"""

    @pytest.mark.smoke
    def test_job_actions_rest_empty(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        rest = platformcenter.client(endpoint="restful")
        auth = platform_auth_headers["admin"]
        job_id = f"fvt-job-rest-{uuid.uuid4().hex[:8]}"

        path = JOB_ACTIONS_PATH.format(job_id=job_id)
        q = "?paging.page=1&paging.page_size=10"
        status, _, res = rest.get(path + q, headers=auth)
        assert status == 200, f"{status}, {res}"
        actions = getattr(res, "actions", []) or []
        assert len(actions) == 0
        paging = getattr(res, "paging", None)
        assert paging is not None

    @pytest.mark.smoke
    def test_job_actions_rest_query_params_smoke(self, ctx, platform_auth_headers):
        """可选过滤参数 fault_type / fault_level 传参不误报（无动作时仍 200）。"""
        platformcenter, _ = _start_stack(ctx)
        rest = platformcenter.client(endpoint="restful")
        auth = platform_auth_headers["admin"]
        job_id = f"fvt-job-filter-{uuid.uuid4().hex[:8]}"
        path = JOB_ACTIONS_PATH.format(job_id=job_id)
        q = (
            f"?paging.page=1&paging.page_size=10"
            f"&fault_type={FAULT_TYPE_GPU_XID}"
            f"&fault_level={FAULT_LEVEL_FATAL}"
        )
        status, _, res = rest.get(path + q, headers=auth)
        assert status == 200, f"{status}, {res}"
        assert len(getattr(res, "actions", []) or []) == 0

    @pytest.mark.smoke
    def test_job_actions_grpc_empty_and_optional_fault_filters(self, ctx, platform_auth_headers):
        platformcenter, _ = _start_stack(ctx)
        gc = _ft_grpc_client(platformcenter)
        hdr = _ft_admin_header(platform_auth_headers)
        import aipilot.v2.platformcenter.faulttolerance.fault_tolerance_pb2 as ft_pb2
        import aipilot.v2.common.paging_pb2 as paging_pb2

        job_id = f"fvt-job-{uuid.uuid4().hex}"

        empty = gc.ListJobFaultToleranceActions(
            ft_pb2.ListJobFaultToleranceActionsRequest(
                header=hdr,
                job_id=job_id,
                paging=paging_pb2.PagingRequest(page=1, page_size=10),
            )
        )
        assert len(empty.actions) == 0

        filtered = gc.ListJobFaultToleranceActions(
            ft_pb2.ListJobFaultToleranceActionsRequest(
                header=hdr,
                job_id=job_id,
                paging=paging_pb2.PagingRequest(page=1, page_size=10),
                fault_type=FAULT_TYPE_GPU_XID,
                fault_level=FAULT_LEVEL_FATAL,
            )
        )
        assert len(filtered.actions) == 0
