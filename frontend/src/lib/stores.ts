import { derived, get, writable } from 'svelte/store';
import type {
  ConnectionDTO,
  ProjectDTO,
  DeploymentDTO,
  ToastMessage,
  DeployLog,
  ReviewDTO,
} from './types';

// Data stores
export const connections = writable<ConnectionDTO[]>([]);
export const projects = writable<ProjectDTO[]>([]);
export const deploymentHistory = writable<DeploymentDTO[]>([]);
/** The newest run of every project on every connection. */
export const latestDeployments = writable<DeploymentDTO[]>([]);
export const pendingDeployments = writable<DeploymentDTO[]>([]);
export const transfers = writable<import('./types').TransferDTO[]>([]);
export const activityLogs = writable<
  { timestamp: string; level: string; category: string; message: string }[]
>([]);
export const manualTransfers = derived(transfers, (items) =>
  items.filter((item) => item.direction !== 'Deployment upload')
);
export const transferSummary = derived(manualTransfers, (items) => {
  const batchKey = (item: import('./types').TransferDTO) =>
    item.batchId
      ? `${item.connectionId}:${item.batchId}`
      : `${item.connectionId}:${item.direction}:${item.startedAt?.slice(0, 10) || 'unknown date'}`;
  const activeBatches = new Set(
    items
      .filter((item) => ['Queued', 'Running', 'Waiting'].includes(item.status))
      .map(batchKey)
  );
  const attentionBatches = new Set(
    items
      .filter((item) =>
        ['Waiting', 'Failed', 'Interrupted'].includes(item.status)
      )
      .map(batchKey)
  );
  return {
    active: items.filter((item) =>
      ['Queued', 'Running', 'Waiting'].includes(item.status)
    ).length,
    attention: items.filter((item) =>
      ['Waiting', 'Failed', 'Interrupted'].includes(item.status)
    ).length,
    activeBatches: activeBatches.size,
    attentionBatches: attentionBatches.size,
  };
});
// Deploy state
export const deployLogs = writable<DeployLog[]>([]);
export const deployPhase = writable<string>('');
export const deployStatus = writable<
  'idle' | 'running' | 'completed' | 'failed' | 'cancelled'
>('idle');
/** The running work only builds and reads; it does not change the server. */
export const preparing = writable(false);
/** A deployment that waits for the decision of the user. */
export const prepared = writable<ReviewDTO | null>(null);
export const activeDeploymentId = writable<number | null>(null);
export const rollingBackId = writable<number | null>(null);

// Toast notifications
let toastCounter = 0;
export const toasts = writable<ToastMessage[]>([]);

export function addToast(
  type: ToastMessage['type'],
  message: string,
  duration = 4000
) {
  const id = ++toastCounter;
  toasts.update((t) => {
    const next = [...t, { id, type, message }];
    // More than three would cover the buttons below. Errors stay longest.
    if (next.length > 3)
      next.splice(
        Math.max(
          0,
          next.slice(0, -1).findIndex((m) => m.type !== 'error')
        ),
        1
      );
    return next;
  });
  setTimeout(() => {
    toasts.update((t) => t.filter((m) => m.id !== id));
  }, duration);
}

// A live attempt exists before SQLite allocates its run ID, also while it is only
// being prepared.
export const activeDeployment = writable<DeploymentDTO | null>(null);

export function beginDeploymentAttempt(
  projectName: string,
  connectionName: string,
  onlyPrepares = false
) {
  const project = get(projects).find((p) => p.name === projectName);
  const connection = get(connections).find((c) => c.name === connectionName);
  const phase = onlyPrepares ? 'build' : 'planning';
  // The output of the preparation belongs to the run that follows.
  if (onlyPrepares) deployLogs.set([]);
  preparing.set(onlyPrepares);
  prepared.set(null);
  deployPhase.set(phase);
  activeDeploymentId.set(0);
  activeDeployment.set({
    id: 0,
    projectId: project?.id ?? 0,
    projectName,
    projectType: project?.projectType,
    buildCommand: project?.buildCommand,
    outputRelPath: project?.outputRelPath,
    connectionId: connection?.id ?? 0,
    connectionName,
    connectionHost: connection?.host,
    connectionPort: connection?.port,
    remoteRoot: connection?.remoteRoot,
    status: 'running',
    currentPhase: phase,
    backupDir: '',
    errorMessage: '',
    startedAt: new Date().toISOString(),
    finishedAt: '',
  });
  deployStatus.set('running');
}

export function updateDeploymentAttempt(update: Partial<DeploymentDTO>) {
  activeDeployment.update((attempt) =>
    attempt ? { ...attempt, ...update } : null
  );
  if (update.id !== undefined) activeDeploymentId.set(update.id);
}
