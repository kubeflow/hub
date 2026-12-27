import { act, waitFor } from '@testing-library/react';
import { mockCatalogModel, mockCatalogModelList } from '~/__mocks__/mockCatalogModelList';
import { testHook } from '~/__tests__/unit/testUtils/hooks';
import { useCatalogModelsBySources } from '~/app/hooks/modelCatalog/useCatalogModelsBySource';
import { CatalogModelList, GetCatalogModelsBySource } from '~/app/modelCatalogTypes';

const getModels = jest.fn<
  ReturnType<GetCatalogModelsBySource>,
  Parameters<GetCatalogModelsBySource>
>();
const mockAPI = { getCatalogModelsBySource: getModels };

jest.mock('~/app/hooks/modelCatalog/useModelCatalogAPI', () => ({
  useModelCatalogAPI: () => ({ api: mockAPI, apiAvailable: true }),
}));

const page = (name: string, nextPageToken = '') =>
  mockCatalogModelList({ items: [mockCatalogModel({ name })], nextPageToken });

const pendingPage = () => {
  let resolve!: (value: CatalogModelList) => void;
  const promise = new Promise<CatalogModelList>((done) => {
    resolve = done;
  });
  return { promise, resolve };
};

describe('useCatalogModelsBySources', () => {
  beforeEach(() => {
    getModels.mockReset();
    getModels.mockResolvedValueOnce(page('old', 'old-token'));
  });

  it('ignores late pages without clearing the loading state or token of a newer search', async () => {
    const oldPage = pendingPage();
    const newPage = pendingPage();
    getModels
      .mockReturnValueOnce(oldPage.promise)
      .mockResolvedValueOnce(page('new', 'new-token'))
      .mockReturnValueOnce(newPage.promise);
    const { result, rerender } = testHook(useCatalogModelsBySources)('', 'models', 10, 'old');
    await waitFor(() => expect(result.current.catalogModels.hasMore).toBe(true));
    act(() => {
      result.current.catalogModels.loadMore();
    });

    rerender('', 'models', 10, 'new');
    await waitFor(() => expect(result.current.catalogModels.nextPageToken).toBe('new-token'));
    act(() => {
      result.current.catalogModels.loadMore();
    });
    await act(async () => {
      oldPage.resolve(page('old-2', 'wrong-token'));
    });

    expect(result.current.catalogModels.items.map((model) => model.name)).toEqual(['new']);
    expect(result.current.catalogModels.nextPageToken).toBe('new-token');
    expect(result.current.catalogModels.isLoadingMore).toBe(true);
    await act(async () => {
      newPage.resolve(page('new-2'));
    });
    expect(result.current.catalogModels.items.map((model) => model.name)).toEqual(['new', 'new-2']);
    expect(result.current.catalogModels.hasMore).toBe(false);
  });

  it('cancels pagination on refresh even when the refreshed search is empty', async () => {
    const pending = pendingPage();
    getModels
      .mockReturnValueOnce(pending.promise)
      .mockResolvedValueOnce(mockCatalogModelList({ items: [], size: 0 }));
    const { result } = testHook(useCatalogModelsBySources)();
    await waitFor(() => expect(result.current.catalogModels.hasMore).toBe(true));
    act(() => {
      result.current.catalogModels.loadMore();
      result.current.refresh();
    });
    await act(async () => {
      pending.resolve(page('stale', 'wrong-token'));
    });
    expect(result.current.catalogModels.items).toHaveLength(0);
    expect(result.current.catalogModels.hasMore).toBe(false);
    expect(getModels.mock.calls[1][0].signal?.aborted).toBe(true);
  });

  it('does not show an error when a filter change aborts the previous page', async () => {
    getModels
      .mockImplementationOnce(
        ({ signal }) =>
          new Promise((_, reject) => {
            signal?.addEventListener('abort', () => reject(new Error('Cancelled')));
          }),
      )
      .mockResolvedValueOnce(page('filtered'));
    const { result, rerender } = testHook(useCatalogModelsBySources)('', 'all');
    await waitFor(() => expect(result.current.catalogModels.hasMore).toBe(true));
    act(() => {
      result.current.catalogModels.loadMore();
    });
    rerender('', 'filtered');
    await waitFor(() => expect(result.current.catalogModels.items[0]?.name).toBe('filtered'));
    expect(getModels.mock.calls[1][0].signal?.aborted).toBe(true);
    expect(result.current.catalogModels.loadMoreError).toBeUndefined();
  });

  it('only requests a page once and cancels it on unmount', async () => {
    const pending = pendingPage();
    getModels.mockReturnValue(pending.promise);
    const { result, unmount } = testHook(useCatalogModelsBySources)();
    await waitFor(() => expect(result.current.catalogModels.hasMore).toBe(true));
    act(() => {
      result.current.catalogModels.loadMore();
      result.current.catalogModels.loadMore();
    });
    expect(getModels).toHaveBeenCalledTimes(2);
    unmount();
    expect(getModels.mock.calls[1][0].signal?.aborted).toBe(true);
  });

  it('keeps the current results and retries the same page after a failure', async () => {
    const error = new Error('Service unavailable');
    getModels.mockRejectedValueOnce(error).mockResolvedValueOnce(page('second'));
    const { result } = testHook(useCatalogModelsBySources)('source', 'models', 5, ' search ');
    await waitFor(() => expect(result.current.catalogModels.hasMore).toBe(true));

    await act(async () => {
      await result.current.catalogModels.loadMore();
    });
    expect(result.current.catalogModels.loadMoreError).toBe(error);
    expect(result.current.catalogModels.items.map((model) => model.name)).toEqual(['old']);
    expect(result.current.catalogModels.hasMore).toBe(true);
    expect(result.current.catalogModels.isLoadingMore).toBe(false);

    await act(async () => {
      await result.current.catalogModels.loadMore();
    });
    expect(getModels.mock.calls[2].slice(1)).toEqual(getModels.mock.calls[1].slice(1));
    expect(getModels.mock.calls[2][3]).toEqual({ pageSize: '5', nextPageToken: 'old-token' });
    expect(result.current.catalogModels.items.map((model) => model.name)).toEqual([
      'old',
      'second',
    ]);
    expect(result.current.catalogModels.loadMoreError).toBeUndefined();
  });
});
