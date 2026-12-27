from __future__ import annotations

from collections.abc import Awaitable, Callable

import pytest

from model_registry.types import ListOptions, Pager, RegisteredModel
from model_registry.types.options import OrderByField


def _make_paged_fn(items: list[str]) -> Callable[[ListOptions], list[RegisteredModel]]:
    """Simulate Model Registry pagination where the last page returns an empty token."""

    def page_fn(options: ListOptions) -> list[RegisteredModel]:
        limit = options.limit or 100
        start = int(options.next_page_token or 0)
        end = start + limit
        page = items[start:end]
        options.next_page_token = str(end) if end < len(items) else ""
        return [RegisteredModel(name=name) for name in page]

    return page_fn


def _make_async_paged_fn(items: list[str]) -> Callable[[ListOptions], Awaitable[list[RegisteredModel]]]:
    """Simulate async Model Registry pagination where the last page returns an empty token."""
    sync_fn = _make_paged_fn(items)

    async def page_fn(options: ListOptions) -> list[RegisteredModel]:
        return sync_fn(options)

    return page_fn


@pytest.mark.parametrize(
    ("items", "page_size"),
    [
        pytest.param(["m1", "m2", "m3", "m4", "m5"], 2, id="multi-page"),
        pytest.param(["m1", "m2", "m3", "m4"], 2, id="exact-page-boundary"),
        pytest.param(["m1", "m2", "m3", "m4", "m5"], 10, id="single-page"),
        pytest.param(["m1"], 10, id="single-item"),
        pytest.param(["m1"], 1, id="single-item-page-size-1"),
        pytest.param([], 10, id="empty"),
    ],
)
def test_pager_reuse_sync(items: list[str], page_size: int):
    """Repeated sync iteration over the same Pager yields every item each time."""
    pager = Pager[RegisteredModel](_make_paged_fn(items)).page_size(page_size)

    first_pass = [m.name for m in pager]
    second_pass = [m.name for m in pager]
    third_pass = [m.name for m in pager]

    assert first_pass == items
    assert second_pass == items
    assert third_pass == items


@pytest.mark.parametrize(
    ("items", "page_size"),
    [
        pytest.param(["m1", "m2", "m3", "m4", "m5"], 2, id="multi-page"),
        pytest.param(["m1", "m2", "m3", "m4"], 2, id="exact-page-boundary"),
        pytest.param(["m1", "m2", "m3", "m4", "m5"], 10, id="single-page"),
        pytest.param(["m1"], 10, id="single-item"),
        pytest.param(["m1"], 1, id="single-item-page-size-1"),
        pytest.param([], 10, id="empty"),
    ],
)
async def test_pager_reuse_async(items: list[str], page_size: int):
    """Repeated async iteration over the same Pager yields every item each time."""
    pager = Pager[RegisteredModel](_make_async_paged_fn(items)).page_size(page_size)

    first_pass = [m.name async for m in pager]
    second_pass = [m.name async for m in pager]
    third_pass = [m.name async for m in pager]

    assert first_pass == items
    assert second_pass == items
    assert third_pass == items


def test_pager_reuse_with_none_next_page_token_sync():
    """Sync Pager resets cleanly even when page_fn never sets next_page_token."""
    items = ["m1", "m2", "m3"]

    def page_fn(_options: ListOptions) -> list[RegisteredModel]:
        return [RegisteredModel(name=name) for name in items]

    pager = Pager[RegisteredModel](page_fn)

    assert [m.name for m in pager] == items
    assert [m.name for m in pager] == items


async def test_pager_reuse_with_none_next_page_token_async():
    """Async Pager resets cleanly even when page_fn never sets next_page_token."""
    items = ["m1", "m2", "m3"]

    async def page_fn(_options: ListOptions) -> list[RegisteredModel]:
        return [RegisteredModel(name=name) for name in items]

    pager = Pager[RegisteredModel](page_fn)

    assert [m.name async for m in pager] == items
    assert [m.name async for m in pager] == items


def test_pager_reuse_after_empty_first_pass_sync():
    """Sync Pager picks up newly added items on a second pass after an empty first pass."""
    items: list[str] = []
    pager = Pager[RegisteredModel](_make_paged_fn(items))

    assert [m.name for m in pager] == []
    items.extend(["m1", "m2"])
    assert [m.name for m in pager] == ["m1", "m2"]


async def test_pager_reuse_after_empty_first_pass_async():
    """Async Pager picks up newly added items on a second pass after an empty first pass."""
    items: list[str] = []
    pager = Pager[RegisteredModel](_make_async_paged_fn(items))

    assert [m.name async for m in pager] == []
    items.extend(["m1", "m2"])
    assert [m.name async for m in pager] == ["m1", "m2"]


def test_pager_reuse_after_none_page_sync():
    """Sync Pager resets cleanly if page_fn returns None on an earlier pass."""
    calls = 0

    def page_fn(options: ListOptions) -> list[RegisteredModel]:
        nonlocal calls
        calls += 1
        options.next_page_token = ""
        if calls == 1:
            return None  # type: ignore[return-value]
        return [RegisteredModel(name="m1"), RegisteredModel(name="m2")]

    pager = Pager[RegisteredModel](page_fn)

    assert [m.name for m in pager] == []
    assert [m.name for m in pager] == ["m1", "m2"]


async def test_pager_reuse_after_none_page_async():
    """Async Pager resets cleanly if page_fn returns None on an earlier pass."""
    calls = 0

    async def page_fn(options: ListOptions) -> list[RegisteredModel]:
        nonlocal calls
        calls += 1
        options.next_page_token = ""
        if calls == 1:
            return None  # type: ignore[return-value]
        return [RegisteredModel(name="m1"), RegisteredModel(name="m2")]

    pager = Pager[RegisteredModel](page_fn)

    assert [m.name async for m in pager] == []
    assert [m.name async for m in pager] == ["m1", "m2"]


def test_pager_preserves_options_across_reuses_sync():
    """Sync Pager keeps limit and ordering options while resetting next_page_token between passes."""
    seen_options: list[tuple[int | None, OrderByField | None, bool, str | None]] = []

    def page_fn(options: ListOptions) -> list[RegisteredModel]:
        seen_options.append((options.limit, options.order_by, options.is_asc, options.next_page_token))
        options.next_page_token = ""
        return [RegisteredModel(name="m1"), RegisteredModel(name="m2")]

    pager = Pager[RegisteredModel](page_fn).page_size(5).order_by_creation_time().descending()

    assert [m.name for m in pager] == ["m1", "m2"]
    assert [m.name for m in pager] == ["m1", "m2"]
    assert seen_options == [
        (5, OrderByField.CREATE_TIME, False, None),
        (5, OrderByField.CREATE_TIME, False, ""),
        (5, OrderByField.CREATE_TIME, False, None),
        (5, OrderByField.CREATE_TIME, False, ""),
    ]


async def test_pager_preserves_options_across_reuses_async():
    """Async Pager keeps limit and ordering options while resetting next_page_token between passes."""
    seen_options: list[tuple[int | None, OrderByField | None, bool, str | None]] = []

    async def page_fn(options: ListOptions) -> list[RegisteredModel]:
        seen_options.append((options.limit, options.order_by, options.is_asc, options.next_page_token))
        options.next_page_token = ""
        return [RegisteredModel(name="m1"), RegisteredModel(name="m2")]

    pager = Pager[RegisteredModel](page_fn).page_size(5).order_by_creation_time().descending()

    assert [m.name async for m in pager] == ["m1", "m2"]
    assert [m.name async for m in pager] == ["m1", "m2"]
    assert seen_options == [
        (5, OrderByField.CREATE_TIME, False, None),
        (5, OrderByField.CREATE_TIME, False, ""),
        (5, OrderByField.CREATE_TIME, False, None),
        (5, OrderByField.CREATE_TIME, False, ""),
    ]


def test_pager_partial_consumption_resumes_then_restarts_sync():
    """Partial sync iteration resumes from the next item and restarts once exhausted."""
    items = ["m1", "m2", "m3", "m4", "m5"]
    pager = Pager[RegisteredModel](_make_paged_fn(items)).page_size(2)

    assert next(pager).name == "m1"
    assert [m.name for m in pager] == ["m2", "m3", "m4", "m5"]
    assert [m.name for m in pager] == items


async def test_pager_partial_consumption_resumes_then_restarts_async():
    """Partial async iteration resumes from the next item and restarts once exhausted."""
    items = ["m1", "m2", "m3", "m4", "m5"]
    pager = Pager[RegisteredModel](_make_async_paged_fn(items)).page_size(2)

    assert (await anext(pager)).name == "m1"
    assert [m.name async for m in pager] == ["m2", "m3", "m4", "m5"]
    assert [m.name async for m in pager] == items
