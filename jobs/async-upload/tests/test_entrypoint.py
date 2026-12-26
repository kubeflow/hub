from pathlib import Path
from unittest.mock import AsyncMock, Mock

import pytest

from job import entrypoint
from job.models import (
    AsyncUploadConfig,
    ModelConfig,
    OCIStorageConfig,
    RegistryConfig,
    S3StorageConfig,
    StorageConfig,
    UpdateArtifactIntent,
)


@pytest.fixture
def s3_client(tmp_path, monkeypatch):
    config = AsyncUploadConfig(
        source=S3StorageConfig(bucket="models", key="current", access_key_id="id", secret_access_key="secret"),
        destination=OCIStorageConfig(uri="localhost:5001/example/model:1", registry="localhost:5001"),
        model=ModelConfig(intent=UpdateArtifactIntent(artifact_id="123")),
        storage=StorageConfig(path=str(tmp_path)),
        registry=RegistryConfig(server_address="test-server"),
        signing_enabled=True,
    )
    s3 = Mock()
    monkeypatch.setattr("job.download._connect_to_s3", lambda *args, **kwargs: (s3, None))
    monkeypatch.setattr(entrypoint, "get_config", lambda: config)
    monkeypatch.setattr(entrypoint, "validate_and_get_model_registry_client", Mock())
    monkeypatch.setattr(entrypoint, "set_artifact_pending", AsyncMock())
    monkeypatch.setattr(entrypoint, "update_model_artifact_uri", AsyncMock(return_value=None))
    monkeypatch.setattr(entrypoint, "write_to_termination_message_path", Mock())
    monkeypatch.setattr(entrypoint, "Signer", Mock())
    return s3


@pytest.mark.asyncio
async def test_only_current_download_is_signed_and_uploaded(s3_client, tmp_path, monkeypatch):
    stale = tmp_path / "old.bin"
    stale.write_bytes(b"previous attempt")
    s3_client.get_paginator.return_value.paginate.return_value = [
        {"Contents": [{"Key": "current-backup/old.bin"}]},
        {"Contents": [{"Key": "current/weights/model.bin"}]},
    ]
    s3_client.download_file.side_effect = lambda bucket, key, path: Path(path).write_bytes(b"weights")

    def upload(config):
        model_dir = Path(config.storage.path)
        assert model_dir.parent == tmp_path
        files = {p.relative_to(model_dir).as_posix() for p in model_dir.rglob("*") if p.is_file()}
        assert files == {"weights/model.bin"}
        entrypoint.Signer.return_value.sign_model.assert_called_once_with(str(model_dir))
        entrypoint.Signer.return_value.verify_model.assert_called_once_with(str(model_dir))
        return "oci://localhost:5001/example/model:1"

    monkeypatch.setattr(entrypoint, "perform_upload", upload)
    await entrypoint.main()

    entrypoint.Signer.return_value.sign_image.assert_called_once_with("localhost:5001/example/model:1")
    entrypoint.update_model_artifact_uri.assert_awaited_once()
    assert list(tmp_path.iterdir()) == [stale]
    assert stale.read_bytes() == b"previous attempt"


@pytest.mark.asyncio
async def test_empty_download_cannot_publish_previous_attempt(s3_client, tmp_path, monkeypatch):
    (tmp_path / "old.bin").write_bytes(b"previous attempt")
    s3_client.get_paginator.return_value.paginate.return_value = [
        {},
        {"Contents": [{"Key": "current/"}, {"Key": "current-backup/old.bin"}]},
    ]
    monkeypatch.setattr(entrypoint, "perform_upload", Mock(return_value="oci://localhost:5001/example/model:1"))

    with pytest.raises(ValueError, match="No model files"):
        await entrypoint.main()

    entrypoint.Signer.return_value.sign_model.assert_not_called()
    entrypoint.perform_upload.assert_not_called()
    entrypoint.update_model_artifact_uri.assert_not_awaited()


@pytest.mark.asyncio
async def test_failed_download_cleans_up_partial_files(s3_client, tmp_path):
    s3_client.get_paginator.return_value.paginate.return_value = [{"Contents": [{"Key": "current/model.bin"}]}]

    def fail_download(bucket, key, path):
        Path(path).write_bytes(b"partial")
        raise OSError("download failed")

    s3_client.download_file.side_effect = fail_download
    with pytest.raises(OSError, match="download failed"):
        await entrypoint.main()

    assert not list(tmp_path.iterdir())
