import '@testing-library/jest-dom';
import React from 'react';
import { renderHook, act } from '@testing-library/react';
import { useQueryParamNamespaces } from 'mod-arch-core';
import { getModelTransferJobByName } from '~/app/api/service';
import {
  TransferJobNotificationsProvider,
  TransferJobNotificationsContext,
} from '~/app/context/TransferJobNotificationsContext';
import { ModelTransferJobStatus } from '~/app/types';

const mockNotification = {
  info: jest.fn(),
  success: jest.fn(),
  error: jest.fn(),
  warning: jest.fn(),
  remove: jest.fn(),
};

jest.mock('~/app/hooks/useNotification', () => ({
  useNotification: () => mockNotification,
}));

jest.mock('mod-arch-core', () => ({
  useQueryParamNamespaces: jest.fn(),
}));

const mockGetModelTransferJobByName = jest.fn();

jest.mock('~/app/api/service', () => ({
  getModelTransferJobByName: jest.fn(() => mockGetModelTransferJobByName),
}));

jest.mock('~/app/utilities/const', () => ({
  URL_PREFIX: '/model-registry',
  BFF_API_VERSION: 'v1',
  POLL_INTERVAL: 1000,
  REGISTRATION_TOAST_TITLES: {
    REGISTER_AND_STORE_STARTED: 'Model transfer job started',
    REGISTER_AND_STORE_SUCCEEDED: 'Model transfer job succeeded',
    REGISTER_AND_STORE_ERROR: 'Model transfer job failed',
  },
}));

jest.mock('~/app/pages/modelRegistry/screens/routeUtils', () => ({
  modelTransferJobsUrl: jest.fn((mrName: string) => `/model-registry/${mrName}/jobs`),
}));

const mockJobResponse = (name: string, status: ModelTransferJobStatus) => ({
  id: `id-${name}`,
  name,
  status,
});

const delay = (ms: number) =>
  new Promise<void>((resolve) => {
    setTimeout(resolve, ms);
  });

const watchedJob = (jobName: string, jobNamespace = 'test-namespace') => ({
  jobName,
  jobNamespace,
  registryName: 'mr-sample',
  displayParams: { versionModelName: 'My Model / v1', mrName: 'mr-sample' },
});

const renderWithWatcher = async (jobName: string, ...others: ReturnType<typeof watchedJob>[]) => {
  const hook = renderHook(() => React.useContext(TransferJobNotificationsContext), {
    wrapper: TransferJobNotificationsProvider,
  });

  await act(async () => {
    hook.result.current.watchJob(watchedJob(jobName));
    others.forEach(hook.result.current.watchJob);
  });
  return hook;
};

describe('TransferJobNotificationsContext', () => {
  beforeEach(() => {
    jest.clearAllMocks();
    jest.useFakeTimers();
    jest.mocked(useQueryParamNamespaces).mockReturnValue({ namespace: 'registry-ns' });
    mockGetModelTransferJobByName.mockReset();
  });

  afterEach(() => {
    jest.useRealTimers();
  });

  it('polls other jobs without repeating a slow request or a completed notification', async () => {
    mockGetModelTransferJobByName.mockImplementation(async (_, __, name: string) => {
      if (name === 'slow') {
        await delay(1500);
      }
      return mockJobResponse(name, ModelTransferJobStatus.COMPLETED);
    });
    await renderWithWatcher('slow', watchedJob('fast'));
    expect(mockNotification.success).toHaveBeenCalledTimes(1);

    await act(async () => {
      await jest.advanceTimersByTimeAsync(3000);
    });
    expect(mockNotification.success).toHaveBeenCalledTimes(2);
    expect(mockGetModelTransferJobByName).toHaveBeenCalledTimes(2);
  });

  it('only watches the same transfer once', async () => {
    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('upload', ModelTransferJobStatus.COMPLETED),
    );
    await renderWithWatcher('upload', watchedJob('upload'));
    expect(mockGetModelTransferJobByName).toHaveBeenCalledTimes(1);
    expect(mockNotification.success).toHaveBeenCalledTimes(1);
  });

  it('continues watching a same-name job in another namespace', async () => {
    mockGetModelTransferJobByName
      .mockResolvedValueOnce(mockJobResponse('upload', ModelTransferJobStatus.COMPLETED))
      .mockResolvedValueOnce(mockJobResponse('upload', ModelTransferJobStatus.RUNNING))
      .mockResolvedValueOnce(mockJobResponse('upload', ModelTransferJobStatus.FAILED));
    await renderWithWatcher('upload', watchedJob('upload', 'other-namespace'));

    await act(async () => {
      await jest.advanceTimersByTimeAsync(1000);
    });
    expect(mockNotification.success).toHaveBeenCalledTimes(1);
    expect(mockNotification.error).toHaveBeenCalledTimes(1);
    expect(mockGetModelTransferJobByName).toHaveBeenLastCalledWith(
      expect.anything(),
      'other-namespace',
      'upload',
    );
  });

  it('keeps polling the original registry namespace after navigation', async () => {
    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('upload', ModelTransferJobStatus.RUNNING),
    );
    const { rerender } = await renderWithWatcher('upload');
    jest.mocked(useQueryParamNamespaces).mockReturnValue({ namespace: 'another-registry-ns' });
    rerender();
    await act(async () => {
      await jest.advanceTimersByTimeAsync(1000);
    });
    expect(getModelTransferJobByName).toHaveBeenLastCalledWith(
      '/model-registry/api/v1/model_registry/mr-sample',
      { namespace: 'registry-ns' },
    );
    expect(mockGetModelTransferJobByName).toHaveBeenCalledTimes(2);
  });

  it('does not notify after the provider unmounts during a request', async () => {
    mockGetModelTransferJobByName.mockImplementation(async () => {
      await delay(500);
      return mockJobResponse('upload', ModelTransferJobStatus.FAILED);
    });
    const { unmount } = await renderWithWatcher('upload');
    unmount();
    expect(mockGetModelTransferJobByName).toHaveBeenCalledWith(
      { signal: expect.objectContaining({ aborted: true }) },
      'test-namespace',
      'upload',
    );
    await jest.advanceTimersByTimeAsync(1000);
    expect(mockNotification.error).not.toHaveBeenCalled();
    expect(mockGetModelTransferJobByName).toHaveBeenCalledTimes(1);
  });

  it('shows success toast when a watched job completes', async () => {
    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('job-1', ModelTransferJobStatus.COMPLETED),
    );
    await renderWithWatcher('job-1');

    expect(mockNotification.success).toHaveBeenCalledWith(
      'Model transfer job succeeded',
      expect.anything(),
    );
  });

  it('shows error toast when a watched job fails', async () => {
    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('job-2', ModelTransferJobStatus.FAILED),
    );
    await renderWithWatcher('job-2');

    expect(mockNotification.error).toHaveBeenCalledWith(
      'Model transfer job failed',
      expect.anything(),
    );
  });

  it('does not show toast for running jobs and keeps polling until completion', async () => {
    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('job-3', ModelTransferJobStatus.RUNNING),
    );
    await renderWithWatcher('job-3');

    expect(mockNotification.success).not.toHaveBeenCalled();
    expect(mockNotification.error).not.toHaveBeenCalled();

    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('job-3', ModelTransferJobStatus.COMPLETED),
    );

    await act(async () => {
      jest.advanceTimersByTime(1000);
      await Promise.resolve();
    });

    expect(mockNotification.success).toHaveBeenCalledWith(
      'Model transfer job succeeded',
      expect.anything(),
    );
  });

  it('silently removes cancelled jobs without showing toast', async () => {
    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('job-4', ModelTransferJobStatus.CANCELLED),
    );
    await renderWithWatcher('job-4');

    expect(mockNotification.success).not.toHaveBeenCalled();
    expect(mockNotification.error).not.toHaveBeenCalled();
  });

  it('handles API errors gracefully and continues polling', async () => {
    mockGetModelTransferJobByName.mockRejectedValueOnce(new Error('Network error'));
    await renderWithWatcher('job-5');

    expect(mockNotification.success).not.toHaveBeenCalled();
    expect(mockNotification.error).not.toHaveBeenCalled();

    mockGetModelTransferJobByName.mockResolvedValue(
      mockJobResponse('job-5', ModelTransferJobStatus.COMPLETED),
    );

    await act(async () => {
      jest.advanceTimersByTime(1000);
      await Promise.resolve();
    });

    expect(mockNotification.success).toHaveBeenCalledWith(
      'Model transfer job succeeded',
      expect.anything(),
    );
  });
});
