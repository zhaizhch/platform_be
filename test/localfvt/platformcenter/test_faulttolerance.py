"""FaultToleranceService 端到端测试。

覆盖以下场景：
  1. ReportNodeFault（仅 gRPC，无 HTTP 上报）：
     - 正常上报 → success=True + record_id；
     - 入参非法 → gRPC 校验错误；
     - 同 (node_name, fault_type) 连续多次上报均成功落库。
  2. ListNodeFaultRecords（REST 经 grpc-gateway）：
     - 按 node_name / fault_type / status 过滤；
     - 分页参数生效，total 与 records 长度自洽。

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


# 列表 REST 的 JSON 仍按 proto 枚举名序列化（来自 grpc-gateway）
FAULT_TYPE_GPU_XID = "GPU_XID_ERROR"
FAULT_TYPE_NODE_DOWN = "NODE_DOWN"
FAULT_LEVEL_WARNING = "FAULT_LEVEL_WARNING"
FAULT_LEVEL_FATAL = "FAULT_LEVEL_FATAL"
STATUS_PENDING = "FAULT_RECORD_STATUS_PENDING"

LIST_PATH = "/api/v2/faulttolerance/records"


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


def _report_req(header, node_name, *, fault_type=None, fault_level=None, timestamp_ns=None, detail="fvt-autogen detail"):
    ft_pb2, _ = _ft_pb()
    if fault_type is None:
        fault_type = ft_pb2.GPU_XID_ERROR
    if fault_level is None:
        fault_level = ft_pb2.FAULT_LEVEL_FATAL
    if timestamp_ns is None:
        timestamp_ns = time.time_ns()
    return ft_pb2.NodeFaultRequest(
        header=header,
        node_name=node_name,
        fault_type=fault_type,
        fault_level=fault_level,
        timestamp=timestamp_ns,
        detail_message=detail,
        pods_name=[],
    )


def _str_fault_to_pb(s: str):
    ft_pb2, _ = _ft_pb()
    m = {
        FAULT_TYPE_GPU_XID: ft_pb2.GPU_XID_ERROR,
        FAULT_TYPE_NODE_DOWN: ft_pb2.NODE_DOWN,
    }
    return m[s]


def _str_level_to_pb(s: str):
    ft_pb2, _ = _ft_pb()
    m = {
        FAULT_LEVEL_WARNING: ft_pb2.FAULT_LEVEL_WARNING,
        FAULT_LEVEL_FATAL: ft_pb2.FAULT_LEVEL_FATAL,
    }
    return m[s]


def _start_stack(ctx):
    platformcenter = ctx.grpc_server("PlatformCenter")
    platformcenter.start()
    jobmanager = ctx.grpc_server("JobManagerServer")
    jobmanager.start()
    wait_for_services(platformcenter, jobmanager)
    return platformcenter, jobmanager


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
            gc.ReportNodeFault(
                _report_req(hdr, _random_node(), fault_type=ft_pb2.FAULT_TYPE_UNSPECIFIED)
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

        nodes = [_random_node("fvt-list") for _ in range(3)]
        combos = [
            (nodes[0], FAULT_TYPE_GPU_XID, FAULT_LEVEL_WARNING),
            (nodes[1], FAULT_TYPE_GPU_XID, FAULT_LEVEL_FATAL),
            (nodes[2], FAULT_TYPE_NODE_DOWN, FAULT_LEVEL_FATAL),
        ]
        created_ids = []
        for n, t, l in combos:
            r = gc.ReportNodeFault(
                _report_req(
                    hdr,
                    n,
                    fault_type=_str_fault_to_pb(t),
                    fault_level=_str_level_to_pb(l),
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
                fault_type=ft_pb2.GPU_ECC_ERROR,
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
        assert got.fault_type == ft_pb2.GPU_ECC_ERROR
        assert got.status == ft_pb2.FAULT_RECORD_STATUS_PENDING
