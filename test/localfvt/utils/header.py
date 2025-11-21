import base64
import uuid

"""
get_basic_auth_header generate the basic type header
:return: {'Authorization': 'Basic base64encoded'}
"""
def get_basic_auth_header(username: str, password: str) -> dict:

    if not isinstance(username, str) or not isinstance(password, str):
        raise TypeError("invalid username or password type")

    credentials = f"{username}:{password}"
    encoded_credentials = base64.b64encode(credentials.encode('utf-8')).decode('utf-8')
    return {
        'Authorization': f'Basic {encoded_credentials}'
    }

"""
get_token generate the basic type token
:return: 'Basic base64encoded'
"""
def get_token(username: str, password: str) -> str:
    if not isinstance(username, str) or not isinstance(password, str):
        raise TypeError("invalid username or password type")

    credentials = f"{username}:{password}"
    encoded_credentials = base64.b64encode(credentials.encode('utf-8')).decode('utf-8')
    return f'Basic {encoded_credentials}'

"""
get_request_header generate the common request header with random trace-id
:return: {'project-id': 'xxx', 'trace-id': 'yyy'}
"""
def get_request_header(project: str=None, organization: str=None, in_management_mode: bool=False) -> dict:

    request_header = {
        'X-Request-ID': str(uuid.uuid4())
    }
    if project:
       request_header['Project-ID'] = project
    if organization:
       request_header['Organization-ID'] = organization
    if in_management_mode:
       request_header['In-Management-Mode'] = str(in_management_mode).lower()

    return request_header
