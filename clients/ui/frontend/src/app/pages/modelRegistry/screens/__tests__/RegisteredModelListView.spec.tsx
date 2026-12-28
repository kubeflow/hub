import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { MemoryRouter } from 'react-router-dom';
import { mockModelVersion } from '~/__mocks__/mockModelVersion';
import { mockRegisteredModel } from '~/__mocks__/mockRegisteredModel';
import { ModelState, ModelVersion } from '~/app/types';
import RegisteredModelListView from '~/app/pages/modelRegistry/screens/RegisteredModels/RegisteredModelListView';
import RegisteredModelsArchiveListView from '~/app/pages/modelRegistry/screens/RegisteredModelsArchive/RegisteredModelsArchiveListView';

const live = mockModelVersion({ id: '1', name: 'Stable', createTimeSinceEpoch: '100' });
const archived = mockModelVersion({
  id: '2',
  name: 'Retired',
  state: ModelState.ARCHIVED,
  createTimeSinceEpoch: '200',
});

const renderModels = (modelVersions: ModelVersion[], isArchive = false) => {
  const List = isArchive ? RegisteredModelsArchiveListView : RegisteredModelListView;
  const model = mockRegisteredModel({
    name: 'Fraud detection',
    state: isArchive ? ModelState.ARCHIVED : ModelState.LIVE,
  });
  return render(
    <MemoryRouter>
      <List registeredModels={[model]} modelVersions={modelVersions} refresh={jest.fn()} />
    </MemoryRouter>,
  );
};

const search = (keyword: string) =>
  fireEvent.change(screen.getByPlaceholderText('Filter by name, description or label'), {
    target: { value: keyword },
  });

describe('Registered model lists', () => {
  it('shows the newest live version even when an archived version is newer', () => {
    renderModels([archived, live]);
    expect(screen.getByTestId('latest-version')).toHaveTextContent('Stable');
  });

  it('keeps the model but omits the version link when all versions are archived', () => {
    renderModels([archived]);
    expect(screen.getByText('Fraud detection')).toBeInTheDocument();
    expect(screen.queryByTestId('latest-version')).not.toBeInTheDocument();
  });

  it('matches older live versions but ignores matches from archived versions', () => {
    renderModels([live, mockModelVersion({ id: '3', name: 'Current' }), archived]);
    search('stable');
    expect(screen.getByTestId('latest-version')).toHaveTextContent('Current');
    search('retired');
    expect(screen.queryByText('Fraud detection')).not.toBeInTheDocument();
  });

  it('keeps the full version history searchable for archived models', () => {
    renderModels([live, archived], true);
    search('stable');
    expect(screen.getByTestId('latest-version')).toHaveTextContent('Retired');
    search('retired');
    expect(screen.getByText('Fraud detection')).toBeInTheDocument();
  });
});
