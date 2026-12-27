import React from 'react';
import { useQueryParamNamespaces } from 'mod-arch-core';
import { useNotification } from '~/app/hooks/useNotification';
import { getModelTransferJobByName } from '~/app/api/service';
import { ModelTransferJobStatus } from '~/app/types';
import {
  BFF_API_VERSION,
  POLL_INTERVAL,
  URL_PREFIX,
  REGISTRATION_TOAST_TITLES,
} from '~/app/utilities/const';
import {
  getRegisterAndStoreToastMessage,
  type RegistrationToastMessagesParams,
} from '~/app/pages/modelRegistry/screens/RegisterModel/registrationToastMessages';

type WatchedJob = {
  jobName: string;
  jobNamespace: string;
  registryName: string;
  displayParams: RegistrationToastMessagesParams;
};

type PendingJob = WatchedJob & {
  fetchJob: ReturnType<typeof getModelTransferJobByName>;
};

type TransferJobNotificationsContextType = {
  watchJob: (job: WatchedJob) => void;
};

export const TransferJobNotificationsContext =
  React.createContext<TransferJobNotificationsContextType>({
    watchJob: () => undefined,
  });

const TERMINAL_STATUSES = new Set<ModelTransferJobStatus>([
  ModelTransferJobStatus.COMPLETED,
  ModelTransferJobStatus.FAILED,
  ModelTransferJobStatus.CANCELLED,
]);

export const TransferJobNotificationsProvider: React.FC<React.PropsWithChildren> = ({
  children,
}) => {
  const notification = useNotification();
  const notificationRef = React.useRef(notification);
  notificationRef.current = notification;

  const queryParams = useQueryParamNamespaces();

  const watchedJobsRef = React.useRef(new Map<string, PendingJob>());
  const [polling, setPolling] = React.useState(false);

  const watchJob = React.useCallback(
    (job: WatchedJob) => {
      // Keep the registry namespace that was selected when the transfer started.
      const hostPath = `${URL_PREFIX}/api/${BFF_API_VERSION}/model_registry/${job.registryName}`;
      const key = JSON.stringify([queryParams.namespace, hostPath, job.jobNamespace, job.jobName]);
      if (!watchedJobsRef.current.has(key)) {
        watchedJobsRef.current.set(key, {
          ...job,
          fetchJob: getModelTransferJobByName(hostPath, queryParams),
        });
        setPolling(true);
      }
    },
    [queryParams],
  );

  React.useEffect(() => {
    if (!polling) {
      return undefined;
    }

    const controller = new AbortController();
    const { signal } = controller;
    const inFlight = new Set<string>();
    const jobs = watchedJobsRef.current;

    const pollJob = async (watched: PendingJob, key: string) => {
      if (inFlight.has(key)) {
        return;
      }

      inFlight.add(key);
      let status: ModelTransferJobStatus;
      try {
        const job = await watched.fetchJob({ signal }, watched.jobNamespace, watched.jobName);
        status = job.status;
      } catch {
        // Retry transient API failures on the next poll.
        return;
      } finally {
        inFlight.delete(key);
      }

      if (signal.aborted || !TERMINAL_STATUSES.has(status)) {
        return;
      }

      jobs.delete(key);
      if (jobs.size === 0) {
        setPolling(false);
      }

      if (status === ModelTransferJobStatus.COMPLETED) {
        notificationRef.current.success(
          REGISTRATION_TOAST_TITLES.REGISTER_AND_STORE_SUCCEEDED,
          getRegisterAndStoreToastMessage(watched.displayParams),
        );
      } else if (status === ModelTransferJobStatus.FAILED) {
        notificationRef.current.error(
          REGISTRATION_TOAST_TITLES.REGISTER_AND_STORE_ERROR,
          getRegisterAndStoreToastMessage(watched.displayParams),
        );
      }
    };

    const pollJobs = () => jobs.forEach(pollJob);
    pollJobs();
    const interval = setInterval(pollJobs, POLL_INTERVAL);
    return () => {
      clearInterval(interval);
      controller.abort();
    };
  }, [polling]);

  const contextValue = React.useMemo(() => ({ watchJob }), [watchJob]);

  return (
    <TransferJobNotificationsContext.Provider value={contextValue}>
      {children}
    </TransferJobNotificationsContext.Provider>
  );
};
