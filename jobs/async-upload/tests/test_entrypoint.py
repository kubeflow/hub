from types import SimpleNamespace

import pytest
from model_registry.types import ArtifactState

from job import entrypoint
from job.models import UpdateArtifactIntent


class FakeArtifact:
    def __init__(self, state):
        self.state = state


class FakeApi:
    def __init__(self, artifact):
        self.artifact = artifact

    async def get_model_artifact_by_id(self, artifact_id):
        return self.artifact

    async def upsert_model_artifact(self, artifact):
        self.artifact = artifact


class FakeClient:
    def __init__(self, artifact):
        self._api = FakeApi(artifact)


@pytest.mark.asyncio
async def test_main_restores_artifact_state_when_download_fails(monkeypatch, tmp_path):
    artifact = FakeArtifact(ArtifactState.LIVE)
    client = FakeClient(artifact)
    config = SimpleNamespace(
        model=SimpleNamespace(intent=UpdateArtifactIntent(artifact_id="artifact-123")),
        registry=object(),
        signing_enabled=False,
        storage=SimpleNamespace(path="/tmp/model"),
    )

    def fail_download(_config):
        raise RuntimeError("download boom")

    monkeypatch.setattr(entrypoint, "get_config", lambda: config)
    monkeypatch.setattr(entrypoint, "validate_and_get_model_registry_client", lambda _registry: client)
    monkeypatch.setattr(entrypoint, "perform_download", fail_download)
    monkeypatch.setattr(entrypoint, "termination_message_path", str(tmp_path / "termination.log"))

    with pytest.raises(RuntimeError, match="download boom"):
        await entrypoint.main()

    assert artifact.state == ArtifactState.LIVE
