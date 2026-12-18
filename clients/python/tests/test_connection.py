import pytest

from model_registry.core import ModelRegistryAPIClient


def test_connection_args():
    """Test connection arguments parsing."""
    # old-style: explicit port
    server_address = "http://localhost"
    port = 8080
    host = f"{server_address}:{port}"

    client = ModelRegistryAPIClient.insecure_connection(server_address, port)
    assert client.config.host == host

    # new-style: port in url
    server_address_with_port = "http://localhost:9090"
    client = ModelRegistryAPIClient.insecure_connection(server_address_with_port, port)
    assert client.config.host == server_address_with_port

    # Secure connection tests
    client = ModelRegistryAPIClient.secure_connection(
        server_address, port, user_token="token"  # noqa: S106
    )
    assert client.config.host == host

    client = ModelRegistryAPIClient.secure_connection(
        server_address_with_port, port, user_token="token"  # noqa: S106
    )
    assert client.config.host == server_address_with_port


@pytest.mark.parametrize(
    ("server_address", "port", "host"),
    [
        ("http://localhost/", 8080, "http://localhost:8080"),
        ("http://localhost:9090/", 8080, "http://localhost:9090"),
        ("https://mr.example.com/", 443, "https://mr.example.com:443"),
    ],
)
def test_connection_trailing_slash(server_address, port, host):
    """A trailing slash in the server address doesn't end up in front of the port."""
    client = ModelRegistryAPIClient.insecure_connection(server_address, port)
    assert client.config.host == host

    client = ModelRegistryAPIClient.secure_connection(server_address, port, user_token="token")  # noqa: S106
    assert client.config.host == host
