"""Tests for the pager."""

from __future__ import annotations

from unittest.mock import AsyncMock, patch

import pytest

from model_registry.core import ModelRegistryAPIClient
from model_registry.types import ListOptions, Pager, RegisteredModel
from mr_openapi import Artifact, ArtifactList, DocArtifact, ModelArtifact

PAGES = [
    pytest.param([[], ["a"]], id="first"),
    pytest.param([["a"], [], ["b"]], id="middle"),
    pytest.param([["a"], []], id="last"),
    pytest.param([[], [], ["a"], [], [], ["b"], []], id="consecutive"),
    pytest.param([[], []], id="all"),
    pytest.param([[]], id="only"),
    pytest.param([["a", "b"], ["c"]], id="none"),
]


def get_page(pages: list[list[str]], options: ListOptions) -> list[RegisteredModel]:
    """Serve a page the way the server does: the last one has an empty token."""
    page = int(options.next_page_token or 0)
    options.next_page_token = str(page + 1) if page + 1 < len(pages) else ""
    return [RegisteredModel(name=name) for name in pages[page]]


@pytest.mark.parametrize("pages", PAGES)
def test_iterates_past_empty_pages(pages: list[list[str]]):
    pager = Pager[RegisteredModel](lambda options: get_page(pages, options))

    assert [item.name for item in pager] == [name for page in pages for name in page]


@pytest.mark.parametrize("pages", PAGES)
async def test_iterates_past_empty_pages_async(pages: list[list[str]]):
    async def page_fn(options: ListOptions) -> list[RegisteredModel]:
        return get_page(pages, options)

    pager = Pager[RegisteredModel](page_fn)

    assert [item.name async for item in pager] == [name for page in pages for name in page]


def get_repeated_page(options: ListOptions, fetches: list[str | None]) -> list[RegisteredModel]:
    """Serve an empty page whose token never changes."""
    fetches.append(options.next_page_token)
    assert len(fetches) < 10, "pager is looping"
    options.next_page_token = "same"  # noqa: S105
    return []


def test_stops_when_an_empty_page_repeats_its_token():
    fetches: list[str | None] = []
    pager = Pager[RegisteredModel](lambda options: get_repeated_page(options, fetches))

    assert list(pager) == []
    assert fetches == [None, "same"]


async def test_stops_when_an_empty_page_repeats_its_token_async():
    fetches: list[str | None] = []

    async def page_fn(options: ListOptions) -> list[RegisteredModel]:
        return get_repeated_page(options, fetches)

    pager = Pager[RegisteredModel](page_fn)

    assert [item async for item in pager] == []
    assert fetches == [None, "same"]


async def test_model_artifacts_after_a_page_of_other_artifacts():
    """get_model_artifacts drops other artifact types, which can leave a page empty."""
    doc = DocArtifact(artifactType="doc-artifact", id="1", name="readme", uri="uri")
    model = ModelArtifact(artifactType="model-artifact", id="2", name="model", uri="uri")
    responses = [
        ArtifactList(items=[Artifact(doc)], nextPageToken="next", pageSize=1, size=1),
        ArtifactList(items=[Artifact(model)], nextPageToken="", pageSize=1, size=1),
    ]

    async def get_artifacts(*_, next_page_token: str | None = None, **__) -> ArtifactList:
        return responses[1 if next_page_token else 0]

    client = ModelRegistryAPIClient.insecure_connection("http://localhost", 8080)
    with patch(
        "model_registry.core.ModelRegistryServiceApi.get_model_version_artifacts",
        AsyncMock(side_effect=get_artifacts),
    ):
        pager = Pager(lambda options: client.get_model_artifacts("1", options)).page_size(1)
        names = [artifact.name async for artifact in pager]

    assert names == ["model"]
