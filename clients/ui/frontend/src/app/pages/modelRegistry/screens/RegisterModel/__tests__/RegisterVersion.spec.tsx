import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import { MemoryRouter } from 'react-router';
import { mockRegisteredModel } from '~/__mocks__/mockRegisteredModel';
import { mockRegisteredModelList } from '~/__mocks__/mockRegisteredModelsList';
import { mockModelVersion } from '~/__mocks__/mockModelVersion';
import { mockModelVersionList } from '~/__mocks__/mockModelVersionList';
import { mockModelArtifact } from '~/__mocks__/mockModelArtifact';
import { mockModelArtifactList } from '~/__mocks__/mockModelArtifactList';
import useModelArtifactsByVersionId from '~/app/hooks/useModelArtifactsByVersionId';
import RegisterVersion from '~/app/pages/modelRegistry/screens/RegisterModel/RegisterVersion';

jest.mock('~/app/context/AppContext', () => ({
  AppContext: React.createContext({ user: { userId: 'author' } }),
}));
jest.mock('mod-arch-kubeflow', () => ({
  Theme: { Patternfly: 'patternfly' },
  useThemeContext: () => ({ isMUITheme: false }),
}));
jest.mock('mod-arch-shared', () => ({
  ApplicationsPage: ({ children }: React.PropsWithChildren) => children,
  ThemeAwareFormGroupWrapper: ({ children }: React.PropsWithChildren) => children,
}));
jest.mock('~/app/hooks/useModelRegistryNamespace', () => ({
  useModelRegistryNamespace: jest.fn(),
}));
jest.mock('~/app/hooks/useNotification', () => ({ useNotification: jest.fn() }));
jest.mock('~/app/hooks/useRegisteredModels', () => () => [
  mockRegisteredModelList({
    items: [mockRegisteredModel({ id: '1' }), mockRegisteredModel({ id: '2' })],
  }),
  true,
]);
jest.mock('~/app/hooks/useModelVersionsByRegisteredModel', () => () => [
  mockModelVersionList({ items: [mockModelVersion({})] }),
  true,
]);
jest.mock('~/app/hooks/useModelArtifactsByVersionId');
jest.mock(
  '~/app/pages/modelRegistry/screens/RegisterModel/RegisteredModelSelector',
  () =>
    function ModelSelector({
      setRegisteredModelId,
    }: {
      setRegisteredModelId: (id: string) => void;
    }) {
      return (
        <select aria-label="Model" onChange={(event) => setRegisteredModelId(event.target.value)}>
          <option value="">Select</option>
          <option value="1">First</option>
          <option value="2">Second</option>
        </select>
      );
    },
);

const setArtifacts = (loaded: boolean, items = [mockModelArtifact()]) =>
  jest
    .mocked(useModelArtifactsByVersionId)
    .mockReturnValue([
      mockModelArtifactList({ items: loaded ? items : [] }),
      loaded,
      undefined,
      jest.fn(),
    ]);

const form = () => (
  <MemoryRouter>
    <RegisterVersion />
  </MemoryRouter>
);

const input = (name: string) => {
  const field = document.querySelector(`input[name="${name}"]`);
  if (!field) {
    throw new Error(`Missing input ${name}`);
  }
  return field;
};
const change = (name: string, value: string) =>
  fireEvent.change(input(name), { target: { value } });
const selectModel = (value: string) =>
  fireEvent.change(screen.getByLabelText('Model'), { target: { value } });

describe('Register version prefill', () => {
  it('preserves edits made while the artifact loads and fills untouched fields', () => {
    setArtifacts(false);
    const { rerender } = render(form());
    selectModel('1');
    change('source-model-format', 'onnx');
    change('location-bucket', 'my-bucket');
    change('location-region', 'temporary');
    change('location-region', '');
    setArtifacts(true);
    rerender(form());

    expect(input('source-model-format')).toHaveValue('onnx');
    expect(input('source-model-format-version')).toHaveValue('test version 1');
    expect(input('location-bucket')).toHaveValue('my-bucket');
    expect(input('location-region')).toHaveValue('');
    expect(input('location-endpoint')).toHaveValue('test-endpoint');
    expect(input('location-path')).toHaveValue('');
  });

  it('keeps the selected URI and waits for the current model before enabling registration', () => {
    setArtifacts(false);
    const { rerender } = render(form());
    selectModel('1');
    change('version-name', 'v2');
    fireEvent.click(screen.getByRole('radio', { name: 'URI' }));
    change('location-uri', 'https://example.org/model');
    expect(screen.getByTestId('create-button')).toBeDisabled();
    setArtifacts(true, []);
    rerender(form());

    expect(input('location-uri')).toHaveValue('https://example.org/model');
    expect(screen.getByTestId('create-button')).toBeEnabled();
  });

  it('does not reuse the previous source when switching models', () => {
    setArtifacts(true);
    const { rerender } = render(form());
    selectModel('1');
    change('version-name', 'v2');
    change('location-path', 'first/v2');
    change('source-model-format', 'onnx');
    expect(screen.getByTestId('create-button')).toBeEnabled();

    setArtifacts(false);
    selectModel('2');
    expect(screen.getByTestId('create-button')).toBeDisabled();
    expect(input('location-endpoint')).toHaveValue('');
    expect(input('location-path')).toHaveValue('');
    setArtifacts(true, [mockModelArtifact({ modelFormatName: 'tensorflow' })]);
    rerender(form());
    expect(input('source-model-format')).toHaveValue('tensorflow');
    expect(input('version-name')).toHaveValue('v2');
    expect(screen.getByTestId('create-button')).toBeDisabled();
  });
});
