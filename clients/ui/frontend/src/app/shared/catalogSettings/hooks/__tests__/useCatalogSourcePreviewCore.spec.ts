import { act, renderHook } from '@testing-library/react';
import {
  CatalogSettingsPreviewTab,
  CatalogSettingsPreviewResult,
} from '~/app/shared/catalogSettings/hooks/previewTypes';
import { useCatalogSourcePreviewCore } from '~/app/shared/catalogSettings/hooks/useCatalogSourcePreviewCore';

const { INCLUDED, EXCLUDED } = CatalogSettingsPreviewTab;
const firstPage = { items: ['first'], summary: 2, nextPageToken: 'next' };

// Resolve requests out of order even if the transport ignores cancellation.
const pendingPage = () => {
  type Page = CatalogSettingsPreviewResult<string, number>;
  let resolve!: (page: Page) => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<Page>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
};

const renderPreview = async () => {
  const previewApi = jest.fn().mockResolvedValue(firstPage);
  const hook = renderHook(
    (source) =>
      useCatalogSourcePreviewCore<string, number, string>({
        canPreview: true,
        isEditMode: false,
        apiAvailable: true,
        buildPreviewRequest: () => source,
        previewApi,
      }),
    { initialProps: 'original' },
  );
  await act(() => hook.result.current.handlePreviewInternal());
  return { ...hook, previewApi };
};

describe('useCatalogSourcePreviewCore', () => {
  it('does not append a late page to a refreshed source or replace its summary', async () => {
    const { result, rerender, previewApi } = await renderPreview();
    const oldPage = pendingPage();
    previewApi.mockReturnValueOnce(oldPage.promise);
    act(() => result.current.handleLoadMore());

    rerender('updated');
    previewApi.mockResolvedValueOnce({ items: ['updated'], summary: 1 });
    await act(() => result.current.handlePreviewInternal());
    await act(async () => {
      oldPage.resolve({ items: ['old'], summary: 2, nextPageToken: 'stale' });
    });

    expect(result.current.previewState.tabStates[INCLUDED]).toMatchObject({
      items: ['updated'],
      hasMore: false,
    });
    expect(result.current.previewState.summary).toBe(1);
    expect(result.current.hasFormChanged).toBe(false);
  });

  it('keeps a new tab loading when the previous tab request fails', async () => {
    const { result, previewApi } = await renderPreview();
    const oldPage = pendingPage();
    const excluded = pendingPage();
    previewApi.mockReturnValueOnce(oldPage.promise).mockReturnValueOnce(excluded.promise);
    act(() => result.current.handleLoadMore());
    act(() => result.current.handleTabChange(EXCLUDED));
    await act(async () => {
      oldPage.reject(new Error('Previous tab failed'));
    });
    expect(result.current.previewState.error).toBeUndefined();
    expect(result.current.previewState.isLoadingInitial).toBe(true);
    expect(result.current.previewState.isLoadingMore).toBe(false);
    await act(async () => {
      excluded.resolve({ items: ['excluded'], summary: 2 });
    });
    expect(result.current.previewState.tabStates[EXCLUDED].items).toEqual(['excluded']);
  });

  it('cancels loading when switching to a cached tab and keeps the cursor for retry', async () => {
    const { result, previewApi } = await renderPreview();
    await act(async () => {
      result.current.handleTabChange(EXCLUDED);
    });
    const oldPage = pendingPage();
    previewApi.mockReturnValueOnce(oldPage.promise);
    act(() => result.current.handleLoadMore());
    act(() => result.current.handleTabChange(INCLUDED));
    expect(result.current.previewState.isLoadingMore).toBe(false);
    await act(async () => {
      oldPage.reject(new Error('Previous tab failed'));
    });
    expect(result.current.previewState.error).toBeUndefined();
    act(() => result.current.handleTabChange(EXCLUDED));
    expect(result.current.previewState.tabStates[EXCLUDED].nextPageToken).toBe('next');
  });

  it('requests each page only once and stops after the final page', async () => {
    const { result, previewApi } = await renderPreview();
    previewApi.mockResolvedValue({ items: ['second'], summary: 2 });
    await act(async () => {
      result.current.handleLoadMore();
      result.current.handleLoadMore();
    });
    await act(async () => {
      result.current.handleLoadMore();
    });
    expect(previewApi).toHaveBeenCalledTimes(2);
    expect(result.current.previewState.tabStates[INCLUDED].items).toEqual(['first', 'second']);
  });
});
