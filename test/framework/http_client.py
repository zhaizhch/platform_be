import json
import http.client
import requests

from . import utils


class HttpClient:
    """ Simple http client wrapper """

    def __init__(self, port):
        self._port = port
        self._conn = http.client.HTTPConnection("localhost", self._port)

    def _parse_response(self, res):
        status = res.status
        headers = res.headers

        body_raw = res.read()
        if len(body_raw) > 0:
            body = utils.json_to_object(body_raw)
        else:
            body = None

        return (status, headers, body)

    def get(self, url, headers={}):
        """ send http GET request """
        self._conn.request("GET", url, headers=headers)
        res = self._conn.getresponse()

        return self._parse_response(res)

    def post(self, url, body="", headers={}):
        """ send http POST request """
        json_body = body
        if not isinstance(body, str):
            json_body = json.dumps(body)
        self._conn.request("POST", url, body=json_body, headers=headers)
        res = self._conn.getresponse()

        return self._parse_response(res)

    def post_with_file(self, url, files, headers={}):
        """ send http POST request with file """
        res = requests.post(f"http://localhost:{self._port}{url}", files=files, headers=headers)
        content = res.content
        body = None
        if len(content) > 0:
            body = utils.json_to_object(content)
        return res.status_code, res.headers, body

    def delete(self, url, body="", headers={}):
        """ send http POST request """
        json_body = body
        if not isinstance(body, str):
            json_body = json.dumps(body)
        self._conn.request("DELETE", url, body=json_body, headers=headers)
        res = self._conn.getresponse()

        return self._parse_response(res)

    def put(self, url, body="", headers={}):
        """ send http PUT request """
        json_body = body
        if not isinstance(body, str):
            json_body = json.dumps(body)
        self._conn.request("PUT", url, body=json_body, headers=headers)
        res = self._conn.getresponse()

        return self._parse_response(res)

    def patch(self, url, body="", headers={}):
        """ send http PATCH request """
        json_body = body
        if not isinstance(body, str):
            json_body = json.dumps(body)
        self._conn.request("PATCH", url, body=json_body, headers=headers)
        res = self._conn.getresponse()

        return self._parse_response(res)

    def get_raw(self, url, headers={}):
        """ send HTTP GET request and return raw body """
        self._conn.request("GET", url, headers=headers)
        res = self._conn.getresponse()

        return res.status, res.headers, str(res.read())
