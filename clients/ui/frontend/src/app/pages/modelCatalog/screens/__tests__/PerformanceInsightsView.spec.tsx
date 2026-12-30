import '@testing-library/jest-dom';
import * as React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { mockCatalogModel } from '~/__mocks__/mockCatalogModelList';
import { mockCatalogFilterOptionsList } from '~/__mocks__/mockCatalogFilterOptionsList';
import { CatalogFilterOptionsList, FilterOperator } from '~/app/modelCatalogTypes';
import { ModelCatalogContextProvider } from '~/app/context/modelCatalog/ModelCatalogContext';
import { useCatalogFilterOptionList } from '~/app/hooks/modelCatalog/useCatalogFilterOptionList';
import PerformanceInsightsView from '~/app/pages/modelCatalog/screens/PerformanceInsightsView';

jest.mock('mod-arch-core', () => ({
  ...jest.requireActual('mod-arch-core'),
  useQueryParamNamespaces: jest.fn(() => ({})),
}));

jest.mock('~/app/hooks/modelCatalog/useCatalogSources', () => ({
  useCatalogSources: jest.fn(() => [{ items: [] }, true, undefined]),
}));

jest.mock('~/app/hooks/modelCatalog/useCatalogLabels', () => ({
  useCatalogLabels: jest.fn(() => [{ items: [] }, true, undefined]),
}));

jest.mock('~/app/hooks/modelCatalog/useCatalogFilterOptionList', () => ({
  useCatalogFilterOptionList: jest.fn(),
}));

jest.mock('~/app/hooks/modelCatalog/useModelCatalogAPIState', () => {
  const emptyList = { items: [], size: 0, pageSize: 10, nextPageToken: '' };
  const apiState = {
    apiAvailable: true,
    api: {
      getPerformanceArtifacts: () => Promise.resolve(emptyList),
      getCatalogModelsBySource: () => Promise.resolve(emptyList),
    },
  };
  return { __esModule: true, default: () => [apiState, jest.fn()] };
});

const renderView = (namedQueries: CatalogFilterOptionsList['namedQueries']) => {
  const filterOptions = mockCatalogFilterOptionsList({ namedQueries });
  jest
    .mocked(useCatalogFilterOptionList)
    .mockReturnValue([filterOptions, true, undefined, jest.fn()]);

  render(
    <MemoryRouter initialEntries={['/model-catalog/source/model/performance-insights']}>
      <ModelCatalogContextProvider>
        <Routes>
          <Route
            path="/model-catalog/:sourceId/:modelName/performance-insights"
            element={<PerformanceInsightsView model={mockCatalogModel({})} />}
          />
        </Routes>
      </ModelCatalogContextProvider>
    </MemoryRouter>,
  );
};

describe('PerformanceInsightsView', () => {
  it('should apply the default performance filters', async () => {
    renderView(mockCatalogFilterOptionsList().namedQueries);

    expect(await screen.findByTestId('workload-type-filter')).toHaveTextContent('Chatbot');
  });

  it('should render without default filters when no named query defines them', async () => {
    renderView({
      'production-ready': { verifiedSource: { operator: FilterOperator.EQUALS, value: true } },
    });

    expect(await screen.findByTestId('workload-type-filter')).toHaveTextContent('Workload type');
  });
});
