import { APIOptions, useFetchState } from 'mod-arch-core';
import React from 'react';
import {
  CatalogFilterOptionsList,
  CatalogModel,
  CatalogModelList,
  ModelCatalogFilterStates,
} from '~/app/modelCatalogTypes';
import { useModelCatalogAPI } from './useModelCatalogAPI';

type PaginatedCatalogModelList = {
  items: CatalogModel[];
  size: number;
  pageSize: number;
  nextPageToken: string;
  loadMore: () => Promise<void>;
  isLoadingMore: boolean;
  loadMoreError?: Error;
  hasMore: boolean;
  refresh: () => void;
};

type ModelList = {
  catalogModels: PaginatedCatalogModelList;
  catalogModelsLoaded: boolean;
  catalogModelsLoadError: Error | undefined;
  refresh: () => void;
};

export const useCatalogModelsBySources = (
  sourceId?: string,
  sourceLabel?: string,
  pageSize = 10,
  searchQuery = '',
  filterData?: ModelCatalogFilterStates,
  filterOptions?: CatalogFilterOptionsList | null,
  filterQuery?: string,
  sortBy?: string | null,
  sortOrder?: string,
  performanceParams?: {
    targetRPS?: number;
    latencyProperty?: string;
    orderBy?: string;
  },
): ModelList => {
  const { api, apiAvailable } = useModelCatalogAPI();

  const [allItems, setAllItems] = React.useState<CatalogModel[]>([]);
  const [totalSize, setTotalSize] = React.useState(0);
  const [nextPageToken, setNextPageToken] = React.useState('');
  const [isLoadingMore, setIsLoadingMore] = React.useState(false);
  const [loadMoreError, setLoadMoreError] = React.useState<Error>();
  const pendingPage = React.useRef<AbortController>();

  const fetchModels = React.useCallback(
    (opts: APIOptions, token?: string): Promise<CatalogModelList> => {
      if (!apiAvailable) {
        return Promise.reject(new Error('API not yet available'));
      }

      return api.getCatalogModelsBySource(
        opts,
        sourceId,
        sourceLabel,
        {
          pageSize: pageSize.toString(),
          ...(token && { nextPageToken: token }),
          ...(sortBy && { orderBy: sortBy }),
          ...(sortOrder && { sortOrder }),
        },
        searchQuery.trim() || undefined,
        filterData,
        filterOptions,
        filterQuery,
        performanceParams,
      );
    },
    [
      api,
      apiAvailable,
      sourceId,
      pageSize,
      searchQuery,
      filterData,
      filterOptions,
      sourceLabel,
      filterQuery,
      sortBy,
      sortOrder,
      performanceParams,
    ],
  );

  const [firstPageData, loaded, error, refetch] = useFetchState(
    fetchModels,
    { items: [], size: 0, pageSize: 10, nextPageToken: '' },
    { initialPromisePurity: true },
  );

  React.useEffect(() => {
    if (loaded && !error) {
      setAllItems(firstPageData.items);
      setTotalSize(firstPageData.size);
      setNextPageToken(firstPageData.nextPageToken);
    }
  }, [firstPageData, loaded, error]);

  const loadMore = React.useCallback(async () => {
    if (!nextPageToken || pendingPage.current || !apiAvailable) {
      return;
    }

    const controller = new AbortController();
    pendingPage.current = controller;
    setIsLoadingMore(true);
    setLoadMoreError(undefined);

    try {
      const response = await fetchModels({ signal: controller.signal }, nextPageToken);
      if (!controller.signal.aborted) {
        setAllItems((prev) => [...prev, ...response.items]);
        setTotalSize(response.size);
        setNextPageToken(response.nextPageToken);
      }
    } catch (err) {
      if (!controller.signal.aborted) {
        setLoadMoreError(err instanceof Error ? err : new Error(String(err)));
      }
    } finally {
      // A new query may already be loading another page.
      if (pendingPage.current === controller) {
        pendingPage.current = undefined;
        setIsLoadingMore(false);
      }
    }
  }, [apiAvailable, fetchModels, nextPageToken]);

  const cancelPendingPage = React.useCallback(() => {
    pendingPage.current?.abort();
    pendingPage.current = undefined;
  }, []);

  const resetPagination = React.useCallback(() => {
    setAllItems([]);
    setTotalSize(0);
    setNextPageToken('');
    setIsLoadingMore(false);
    setLoadMoreError(undefined);
  }, []);

  React.useEffect(() => {
    resetPagination();
    return cancelPendingPage;
  }, [fetchModels, cancelPendingPage, resetPagination]);

  const refresh = React.useCallback(() => {
    cancelPendingPage();
    resetPagination();
    refetch();
  }, [cancelPendingPage, resetPagination, refetch]);

  const paginatedData: PaginatedCatalogModelList = {
    items: allItems,
    size: totalSize,
    pageSize: firstPageData.pageSize,
    nextPageToken,
    loadMore,
    isLoadingMore,
    loadMoreError,
    hasMore: Boolean(nextPageToken),
    refresh,
  };

  return {
    catalogModels: paginatedData,
    catalogModelsLoaded: loaded,
    catalogModelsLoadError: error,
    refresh,
  };
};
