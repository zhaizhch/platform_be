import base64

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
