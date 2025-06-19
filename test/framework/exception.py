import grpc


class RPCException(grpc.RpcError):
    def __init__(self, code, reason, msg):
        self.code = code
        self.reason = reason
        self.message = msg
