import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import '@testing-library/jest-dom';
import CatalogGalleryLayout from '~/app/shared/components/catalog/CatalogGalleryLayout';

jest.mock('~/app/shared/components/ScrollViewOnMount', () => () => null);

it('shows page errors alongside the existing cards and keeps the load more button available', () => {
  const onLoadMore = jest.fn();
  render(
    <CatalogGalleryLayout
      items={['First model']}
      loaded
      loadError={undefined}
      getItemKey={(name) => name}
      renderCard={(name) => <span>{name}</span>}
      hasMore
      onLoadMore={onLoadMore}
      loadMoreLabel="Load more models"
      loadMoreError={new Error('Service unavailable')}
    />,
  );

  expect(screen.getByText('First model')).toBeInTheDocument();
  expect(screen.getByText('Service unavailable')).toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Load more models' }));
  expect(onLoadMore).toHaveBeenCalledTimes(1);
});
