// Keeps the stores up to date with what the backend reports.
import { tick } from 'svelte';
import { get } from 'svelte/store';
import {
  activeDeploymentId,
  activityLogs,
  addToast,
  beginDeploymentAttempt,
  deployLogs,
  deployPhase,
  deployStatus,
  prepared,
  preparing,
  transfers,
  updateDeploymentAttempt,
} from './stores';
import type { ReviewDTO, TransferDTO } from './types';
import { getTransfers, onEvent } from './wailsjs';
import {
  focusPane,
  loadProfiles,
  loadRuns,
  reviewing,
  selectedConnectionId,
  selectedProjectId,
  showLiveRun,
} from './workspace';

/** The work has ended, so another target can be chosen again. */
function finish(status: 'idle' | 'completed' | 'failed' | 'cancelled') {
  preparing.set(false);
  deployStatus.set(status);
}

// A folder of small files sends thousands of events per second. The window is
// brought up to date ten times per second instead.
const changed = new Map<string, TransferDTO>();
let logged: { [key: string]: string }[] = [];
let timer: ReturnType<typeof setTimeout> | undefined;
const UNFINISHED = [
  'Queued',
  'Running',
  'Waiting',
  'Interrupted',
  'Failed',
  'Cancelled',
];
function later() {
  timer ??= setTimeout(flush, 100);
}
function flush() {
  timer = undefined;
  if (logged.length) {
    const lines = logged.slice(-1000) as any[];
    logged = [];
    activityLogs.update((xs) => [...xs, ...lines].slice(-1000));
  }
  if (!changed.size) return;
  const updates = new Map(changed);
  changed.clear();
  transfers.update((current) => {
    const known = current.map((item) => {
      const update = updates.get(item.id);
      updates.delete(item.id);
      return update ?? item;
    });
    let finished = 0;
    return [...[...updates.values()].reverse(), ...known].filter(
      (item) => UNFINISHED.includes(item.status) || ++finished <= 500
    );
  });
}

export function connectEvents(): () => void {
  const stops: (() => void)[] = [];

  // Events received during loading take precedence over the earlier snapshot.
  void getTransfers()
    .then((snapshot) => {
      transfers.update((current) => {
        const ids = new Set(current.map((item) => item.id));
        return [...current, ...snapshot.filter((item) => !ids.has(item.id))];
      });
    })
    .catch((error) =>
      addToast('error', `Could not load transfers: ${error.message}`)
    );

  // Listen for backend Wails events
  stops.push(
    onEvent('deploy:log', (data: { stream: string; line: string }) => {
      const line = String(data?.line ?? '');
      const stamp = new Date().toLocaleTimeString([], {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      });
      deployLogs.update((logs) => [
        ...logs.slice(-1999),
        { ...data, line: `${stamp}  ${line}` },
      ]);
    })
  );

  stops.push(
    onEvent(
      'deploy:started',
      (data: {
        project: string;
        connection: string;
        preparing: boolean;
        backupMode?: string;
        deleteExtra?: boolean;
      }) => {
        beginDeploymentAttempt(data.project, data.connection, data.preparing);
        if (data.preparing) return;
        updateDeploymentAttempt({
          backupMode: data.backupMode || 'all',
          deleteExtra: data.deleteExtra,
        });
        if (get(reviewing)) showLiveRun();
      }
    )
  );

  stops.push(
    onEvent('deploy:prepared', (review: ReviewDTO) => {
      finish('idle');
      updateDeploymentAttempt({ status: 'prepared' });
      prepared.set(review);
      const changed = review.changes.length > 0;
      if (changed) {
        // The run that was started has ended without a change.
        selectedProjectId.set(review.projectId);
        selectedConnectionId.set(review.connectionId);
        reviewing.set(true);
      } else if (!get(reviewing))
        addToast('success', 'The deployment is prepared. Review it to start.');
      // The button that had the focus is gone.
      if (get(reviewing))
        void tick().then(
          () => document.activeElement === document.body && focusPane('detail')
        );
    })
  );

  stops.push(
    onEvent('deploy:phase', (data: { deploymentId: number; phase: string }) => {
      deployPhase.set(data.phase);
      updateDeploymentAttempt({ currentPhase: data.phase });
    })
  );

  stops.push(
    onEvent('deploy:recorded', (data: { deploymentId: number }) => {
      updateDeploymentAttempt({ id: data.deploymentId });
      void loadRuns();
      // Starting a run also links the project to its connection.
      void loadProfiles();
    })
  );

  stops.push(
    onEvent('deploy:complete', (data: { deploymentId: number }) => {
      updateDeploymentAttempt({
        id: data.deploymentId,
        status: 'completed',
        currentPhase: 'done',
        finishedAt: new Date().toISOString(),
      });
      finish('completed');
      deployPhase.set('done');
      activeDeploymentId.set(data.deploymentId);
      addToast('success', `Deployment #${data.deploymentId} completed`);
      void loadRuns();
    })
  );

  stops.push(
    onEvent('deploy:error', (data: { deploymentId: number; error: string }) => {
      updateDeploymentAttempt({
        id: data.deploymentId,
        status: 'failed',
        errorMessage: data.error,
        finishedAt: new Date().toISOString(),
      });
      // A failed preparation is explained by its run, which has the output.
      const show = get(preparing) && get(reviewing) && data.deploymentId > 0;
      finish('failed');
      activeDeploymentId.set(data.deploymentId);
      if (show) showLiveRun();
      const stamp = new Date().toLocaleTimeString([], {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      });
      deployLogs.update((logs) => [
        ...logs.slice(-1999),
        {
          stream: 'stderr',
          line: `${stamp}  ${data.deploymentId ? `Deployment #${data.deploymentId}` : 'Deployment preparation'} failed: ${data.error}`,
        },
      ]);
      addToast(
        'error',
        `${data.deploymentId ? `Deployment #${data.deploymentId}` : 'Deployment preparation'} failed: ${data.error}`
      );
      void loadRuns();
    })
  );

  stops.push(
    onEvent(
      'deploy:cancelled',
      (data: { deploymentId: number; error: string }) => {
        updateDeploymentAttempt({
          id: data.deploymentId || 0,
          status: 'cancelled',
          cancelled: true,
          errorMessage: data.error,
          finishedAt: new Date().toISOString(),
        });
        finish('cancelled');
        activeDeploymentId.set(data.deploymentId || null);
        addToast(
          'info',
          data.deploymentId
            ? `Deployment #${data.deploymentId} cancelled`
            : 'Cancelled. Nothing was changed on the server.'
        );
        void loadRuns();
      }
    )
  );
  stops.push(
    onEvent('transfer:batch', (entries: TransferDTO[]) => {
      if (!Array.isArray(entries)) return;
      transfers.update((current) => {
        const ids = new Set(current.map((entry) => entry.id));
        // They come in the order of the queue, the list is newest first.
        return [
          ...entries
            .filter((entry) => !entry.deploymentId && !ids.has(entry.id))
            .reverse(),
          ...current,
        ];
      });
    })
  );
  stops.push(
    onEvent('transfer:changed', (data: any) => {
      if (
        !data?.id ||
        data.deploymentId ||
        data.direction === 'Deployment upload'
      )
        return;
      changed.set(data.id, data);
      later();
    })
  );
  stops.push(
    onEvent('deploy:phase', (data: any) => {
      if (data?.phase)
        activityLogs.update((xs) => [
          ...xs.slice(-999),
          {
            timestamp: new Date().toISOString(),
            level: 'INFO',
            category: 'Deployment',
            message: `Deployment phase: ${data.phase}`,
          },
        ]);
    })
  );
  stops.push(
    onEvent('deploy:complete', (data: any) =>
      activityLogs.update((xs) => [
        ...xs.slice(-999),
        {
          timestamp: new Date().toISOString(),
          level: 'SUCCESS',
          category: 'Deployment',
          message: `Deployment #${data.deploymentId} completed`,
        },
      ])
    )
  );
  stops.push(
    onEvent('deploy:error', (data: any) =>
      activityLogs.update((xs) => [
        ...xs.slice(-999),
        {
          timestamp: new Date().toISOString(),
          level: 'ERROR',
          category: 'Deployment',
          message: `${data.deploymentId ? `Deployment #${data.deploymentId}` : 'Deployment preparation'} failed: ${data.error}`,
        },
      ])
    )
  );
  stops.push(
    onEvent('transfer:log', (data: any) => {
      if (data?.message) {
        const line = String(data.message);
        const upper = line.toUpperCase();
        const category = upper.startsWith('BUILD ')
          ? 'Build'
          : upper.includes('BACKUP') || upper.includes('RESTORE')
            ? 'Backup'
            : upper.startsWith('DEPLOYMENT ')
              ? 'Deployment'
              : 'Transfer';
        logged.push({
          ...data,
          category,
          message: line.replace(/^(BUILD|DEPLOYMENT) /, ''),
        });
        later();
      }
    })
  );

  return () => stops.forEach((stop) => stop());
}
