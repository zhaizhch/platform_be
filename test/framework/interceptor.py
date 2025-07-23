""" grpc interceptors """
import grpc
from grpc_status import rpc_status

from . import exception as ex


# pylint: disable=too-few-public-methods
class ExceptionClientInterceptor(grpc.UnaryUnaryClientInterceptor):
    """ convert the error response """

    def intercept_unary_unary(self,
                              continuation,
                              client_call_details,
                              request):
        response = continuation(client_call_details, request)
        exception = response.exception()
        if not isinstance(exception, grpc.RpcError):
            return response
        status = rpc_status.from_call(exception)
        if not status:  # non rich status
            return response
        try:
            # pylint: disable=import-outside-toplevel
            from platform.v2.common.response_pb2 import ErrorResponse
        except ImportError:
            return response
        for detail in status.details:
            if detail.Is(ErrorResponse.DESCRIPTOR):
                resp = ErrorResponse()
                detail.Unpack(resp)
                raise ex.RPCException(
                    resp.code, resp.reason, resp.message)
        return response
