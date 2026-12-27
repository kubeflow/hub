import * as React from 'react';
import { isEqual } from 'lodash-es';
import { APIOptions } from 'mod-arch-core';
import { PreviewCatalogSourceQueryParams } from '~/app/modelCatalogTypes';
import {
  CatalogSettingsPreviewResult,
  CatalogSettingsPreviewTab,
  CatalogSettingsPreviewTabState,
  createInitialPreviewTabState,
  DEFAULT_PREVIEW_PAGE_SIZE,
  getTargetPreviewTab,
} from './previewTypes';

export type CatalogSettingsPreviewCoreState<TItem, TSummary, TRequest> = {
  isLoadingInitial: boolean;
  isLoadingMore: boolean;
  summary?: TSummary;
  tabStates: Record<CatalogSettingsPreviewTab, CatalogSettingsPreviewTabState<TItem>>;
  error?: Error;
  lastPreviewedData?: TRequest;
  activeTab: CatalogSettingsPreviewTab;
};

export type UseCatalogSourcePreviewCoreOptions<TItem, TSummary, TRequest> = {
  canPreview: boolean;
  isEditMode: boolean;
  apiAvailable: boolean;
  buildPreviewRequest: () => TRequest;
  previewApi: (
    opts: APIOptions,
    data: TRequest,
    queryParams?: PreviewCatalogSourceQueryParams,
  ) => Promise<CatalogSettingsPreviewResult<TItem, TSummary>>;
};

export type UseCatalogSourcePreviewCoreResult<TItem, TSummary, TRequest> = {
  previewState: CatalogSettingsPreviewCoreState<TItem, TSummary, TRequest>;
  handlePreviewInternal: (options?: {
    loadMore?: boolean;
    switchToTab?: CatalogSettingsPreviewTab;
  }) => Promise<void>;
  handleTabChange: (tab: CatalogSettingsPreviewTab) => void;
  handleLoadMore: () => void;
  hasFormChanged: boolean;
};

const createInitialPreviewState = <TItem, TSummary, TRequest>(): CatalogSettingsPreviewCoreState<
  TItem,
  TSummary,
  TRequest
> => ({
  isLoadingInitial: false,
  isLoadingMore: false,
  tabStates: {
    [CatalogSettingsPreviewTab.INCLUDED]: createInitialPreviewTabState<TItem>(),
    [CatalogSettingsPreviewTab.EXCLUDED]: createInitialPreviewTabState<TItem>(),
  },
  activeTab: CatalogSettingsPreviewTab.INCLUDED,
});

export const useCatalogSourcePreviewCore = <TItem, TSummary, TRequest>({
  canPreview,
  isEditMode,
  apiAvailable,
  buildPreviewRequest,
  previewApi,
}: UseCatalogSourcePreviewCoreOptions<
  TItem,
  TSummary,
  TRequest
>): UseCatalogSourcePreviewCoreResult<TItem, TSummary, TRequest> => {
  const [previewState, setPreviewState] = React.useState(
    createInitialPreviewState<TItem, TSummary, TRequest>,
  );

  const previewStateRef = React.useRef(previewState);
  previewStateRef.current = previewState;

  // Loading and errors belong to the active preview, even when switching to a cached tab.
  const activeRequest = React.useRef<AbortController>();
  const cancelPreview = React.useCallback(() => {
    activeRequest.current?.abort();
    activeRequest.current = undefined;
  }, []);
  React.useEffect(() => cancelPreview, [cancelPreview]);

  const hasFormChanged = React.useMemo(() => {
    if (!previewState.lastPreviewedData) {
      return false;
    }
    return !isEqual(buildPreviewRequest(), previewState.lastPreviewedData);
  }, [buildPreviewRequest, previewState.lastPreviewedData]);

  const handlePreviewInternal = React.useCallback(
    async (options?: { loadMore?: boolean; switchToTab?: CatalogSettingsPreviewTab }) => {
      const { loadMore = false, switchToTab } = options ?? {};
      const isFreshPreview = !loadMore && !switchToTab;
      const currentState = previewStateRef.current;
      const targetTab = getTargetPreviewTab(
        isFreshPreview,
        switchToTab,
        currentState.activeTab,
        CatalogSettingsPreviewTab.INCLUDED,
      );

      if (loadMore && (activeRequest.current || !currentState.tabStates[targetTab].hasMore)) {
        return;
      }

      cancelPreview();
      if (!apiAvailable) {
        setPreviewState((prev) => ({
          ...prev,
          isLoadingInitial: false,
          isLoadingMore: false,
          error: new Error('API is not available'),
        }));
        return;
      }

      if (isFreshPreview) {
        setPreviewState({
          ...createInitialPreviewState<TItem, TSummary, TRequest>(),
          isLoadingInitial: true,
        });
      } else if (loadMore) {
        setPreviewState((prev) => ({ ...prev, isLoadingMore: true }));
      } else if (switchToTab) {
        setPreviewState((prev) => ({
          ...prev,
          activeTab: switchToTab,
          isLoadingInitial: true,
          isLoadingMore: false,
        }));
      }

      let requestData: TRequest;
      if (isFreshPreview) {
        requestData = buildPreviewRequest();
      } else if (currentState.lastPreviewedData) {
        requestData = currentState.lastPreviewedData;
      } else {
        return handlePreviewInternal();
      }

      const nextPageToken = loadMore ? currentState.tabStates[targetTab].nextPageToken : undefined;

      const controller = new AbortController();
      activeRequest.current = controller;
      const { signal } = controller;
      try {
        const result = await previewApi({ signal }, requestData, {
          filterStatus: targetTab,
          pageSize: DEFAULT_PREVIEW_PAGE_SIZE,
          nextPageToken,
        });
        if (signal.aborted) {
          return;
        }

        setPreviewState((prev) => {
          const currentTabState = prev.tabStates[targetTab];
          const newItems = loadMore ? [...currentTabState.items, ...result.items] : result.items;

          return {
            ...prev,
            isLoadingInitial: false,
            isLoadingMore: false,
            summary: result.summary,
            lastPreviewedData: isFreshPreview ? requestData : prev.lastPreviewedData,
            tabStates: {
              ...prev.tabStates,
              [targetTab]: {
                items: newItems,
                nextPageToken: result.nextPageToken,
                hasMore: !!result.nextPageToken && result.items.length > 0,
              },
            },
            error: undefined,
          };
        });
      } catch (error) {
        if (signal.aborted) {
          return;
        }
        const err = error instanceof Error ? error : new Error('Failed to preview source');
        setPreviewState((prev) => ({
          ...prev,
          isLoadingInitial: false,
          isLoadingMore: false,
          error: err,
        }));
      } finally {
        if (activeRequest.current === controller) {
          activeRequest.current = undefined;
        }
      }
    },
    [apiAvailable, buildPreviewRequest, cancelPreview, previewApi],
  );

  const handleTabChange = React.useCallback(
    (newTab: CatalogSettingsPreviewTab) => {
      const currentState = previewStateRef.current;
      if (newTab === currentState.activeTab) {
        return;
      }
      const tabState = currentState.tabStates[newTab];
      if (tabState.items.length === 0) {
        handlePreviewInternal({ switchToTab: newTab });
      } else {
        cancelPreview();
        setPreviewState((prev) => ({
          ...prev,
          activeTab: newTab,
          isLoadingInitial: false,
          isLoadingMore: false,
          error: undefined,
        }));
      }
    },
    [cancelPreview, handlePreviewInternal],
  );

  const handleLoadMore = React.useCallback(() => {
    handlePreviewInternal({ loadMore: true });
  }, [handlePreviewInternal]);

  // Auto-preview when entering edit mode once preview is ready and API is available.
  React.useEffect(() => {
    if (!isEditMode || !apiAvailable || !canPreview) {
      return;
    }

    const state = previewStateRef.current;
    if (state.lastPreviewedData) {
      return;
    }

    const hasNoResults = state.tabStates[CatalogSettingsPreviewTab.INCLUDED].items.length === 0;
    if (!hasNoResults) {
      return;
    }

    void handlePreviewInternal();
  }, [isEditMode, apiAvailable, canPreview, handlePreviewInternal]);

  return {
    previewState,
    handlePreviewInternal,
    handleTabChange,
    handleLoadMore,
    hasFormChanged,
  };
};
