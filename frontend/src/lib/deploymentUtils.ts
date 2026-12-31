import type {
  DeploymentDTO,
  DeploymentFileDTO,
  DeploymentExecutionStatus,
  Question,
} from './types';
import type { IconName } from './icons';

export interface PipelineStage {
  key: string;
  label: string;
  description: string;
  isDestructive?: boolean;
}

export const DEPLOYMENT_STAGES: PipelineStage[] = [
  {
    key: 'build',
    label: 'Build',
    description: 'Compile source and assemble deployable artifacts',
  },
  {
    key: 'planning',
    label: 'Check build files',
    description:
      'Calculate local SHA-256 digests and validate safe relative paths',
  },
  {
    key: 'discover',
    label: 'Read server files',
    description: 'Inspect existing remote directory tree before making changes',
  },
  {
    key: 'backup',
    label: 'Back up server files',
    description:
      'Copy server files to this PC, compare their sizes and record SHA-256 checksums',
  },
  {
    key: 'verify_backup',
    label: 'Check backup',
    description:
      'Read the server again and stop if a file changed while it was copied',
  },
  {
    key: 'upload',
    label: 'Upload',
    description:
      'Upload changed files under temporary names, read them back and compare their SHA-256. The site does not change yet',
  },
  {
    key: 'iis_offline',
    label: 'Take site offline',
    description:
      'Quiesce ASP.NET Core host using app_offline.htm to unlock locked DLLs',
  },
  {
    key: 'verify_upload',
    label: 'Replace and check',
    description:
      'Put each file in place, then read it back and compare its SHA-256',
  },
  {
    key: 'delete',
    label: 'Delete extra files',
    description:
      'Delete server files that are not in this build. Only runs when requested',
    isDestructive: true,
  },
  {
    key: 'complete',
    label: 'Save result',
    description: 'Save the result of the run',
  },
];

export interface StatusMeta {
  key: DeploymentExecutionStatus;
  label: string;
  badgeClass: string;
  icon: IconName;
  spin: boolean;
  desc: string;
}

/**
 * Resolves the explicit status of a deployment run based on backend state.
 */
export function resolveDeploymentStatus(
  d: DeploymentDTO,
  activeDeploymentId: number | null,
  isGlobalDeployRunning: boolean,
  activeRollbackId: number | null = null
): StatusMeta {
  // 1. Actively rolling back right now
  if (activeRollbackId === d.id) {
    return {
      key: 'rolling_back',
      label: 'Rolling back',
      badgeClass: 'badge-warning',
      icon: 'rollback',
      spin: true,
      desc: 'Restoring remote host to previous verified backup snapshot',
    };
  }

  // 2. Rollback was attempted but failed
  if (d.rollbackStatus === 'failed' && d.status !== 'rolled_back') {
    return {
      key: 'rollback_failed',
      label: 'Rollback failed',
      badgeClass: 'badge-danger',
      icon: 'error',
      spin: false,
      desc: d.rollbackError || 'The rollback did not finish',
    };
  }

  // 3. Successfully rolled back
  if (d.status === 'rolled_back') {
    return {
      key: 'rolled_back',
      label: 'Rolled back',
      badgeClass: 'badge-gray',
      icon: 'rollback',
      spin: false,
      desc: 'Remote host was restored from verified backup snapshot',
    };
  }

  // 4. Cancelled mid-deployment
  if (
    d.cancelled === true ||
    d.status === 'cancelled' ||
    (d.errorMessage &&
      (d.errorMessage.includes('context canceled') ||
        d.errorMessage.toLowerCase().includes('cancelled') ||
        d.errorMessage.toLowerCase().includes('canceled')))
  ) {
    return {
      key: 'cancelled',
      label: 'Cancelled',
      badgeClass: 'badge-warning',
      icon: 'warning',
      spin: false,
      desc: 'Deployment was stopped before completing all transfer stages',
    };
  }

  // 5. Interrupted (persisted as 'running' in SQLite from an earlier crashed session)
  const isCurrentlyActiveInSession =
    isGlobalDeployRunning && activeDeploymentId === d.id;

  if (d.status === 'running' && !isCurrentlyActiveInSession) {
    return {
      key: 'interrupted',
      label: 'Interrupted',
      badgeClass: 'badge-warning',
      icon: 'warning',
      spin: false,
      desc: d.changedServer
        ? 'QuickFTP stopped during this run. The server may hold a mix of old and new files.'
        : 'QuickFTP stopped before this run changed anything on the server.',
    };
  }

  // 6. Actively running in current session
  if (d.status === 'running' && isCurrentlyActiveInSession) {
    return {
      key: 'running',
      label: 'Running',
      badgeClass: 'badge-info',
      icon: 'loader',
      spin: true,
      desc: 'Deployment pipeline is currently executing',
    };
  }

  // 7. Succeeded (completed)
  if (d.status === 'completed') {
    return {
      key: 'completed',
      label: 'Success',
      badgeClass: 'badge-success',
      icon: 'success',
      spin: false,
      desc: 'Every file of the build was read from the server and matched',
    };
  }

  // 8. Failed
  if (d.status === 'failed') {
    return {
      key: 'failed',
      label: 'Failed',
      badgeClass: 'badge-danger',
      icon: 'error',
      spin: false,
      desc: d.errorMessage || 'Deployment failed during execution',
    };
  }

  // Default fallback
  return {
    key: 'queued',
    label: d.status || 'Queued',
    badgeClass: 'badge-gray',
    icon: 'clock',
    spin: false,
    desc: 'Deployment is queued for execution',
  };
}

/**
 * Stages this run was never going to do, so they must not look completed.
 */
export function skippedStages(d: DeploymentDTO): Set<string> {
  const withoutBackup =
    d.backupMode === 'none' ||
    // Older runs did not record the mode, but every backup left a folder.
    (!d.backupMode && d.status === 'completed' && !d.backupDir);
  if (withoutBackup) return new Set(['backup', 'verify_backup', 'delete']);
  return new Set(d.backupMode && !d.deleteExtra ? ['delete'] : []);
}

/**
 * The journal has one entry for every state of a file. Only the last one says
 * what became of it.
 */
export function latestStates(
  entries: DeploymentFileDTO[]
): DeploymentFileDTO[] {
  const latest = new Map<string, DeploymentFileDTO>();
  for (const entry of entries) {
    const key = `${entry.stage}:${entry.relativePath}`;
    if ((latest.get(key)?.id ?? -1) < entry.id) latest.set(key, entry);
  }
  return [...latest.values()];
}

/**
 * Resolves the state of an individual pipeline stage for a deployment run.
 */
export function resolveStageState(
  stageKey: string,
  currentPhase: string,
  overallStatus: DeploymentExecutionStatus,
  hasOfflinePage = false,
  skipped: ReadonlySet<string> = new Set()
): 'pending' | 'running' | 'completed' | 'failed' | 'cancelled' | 'skipped' {
  // If stage is IIS and offline page was not configured, it was skipped
  if (
    stageKey === 'iis_offline' &&
    !hasOfflinePage &&
    currentPhase !== 'iis_offline'
  ) {
    return 'skipped';
  }
  if (skipped.has(stageKey)) return 'skipped';

  const stageKeys = DEPLOYMENT_STAGES.map((s) => s.key);
  const currentIdx = stageKeys.indexOf(currentPhase);
  const targetIdx = stageKeys.indexOf(stageKey);

  if (overallStatus === 'completed') {
    return 'completed';
  }

  if (overallStatus === 'failed' && stageKey === currentPhase) {
    return 'failed';
  }

  if (overallStatus === 'cancelled' && stageKey === currentPhase) {
    return 'cancelled';
  }

  if (overallStatus === 'running') {
    if (stageKey === currentPhase) return 'running';
    if (currentIdx >= 0 && targetIdx < currentIdx) return 'completed';
    return 'pending';
  }

  if (
    overallStatus === 'interrupted' ||
    overallStatus === 'failed' ||
    overallStatus === 'cancelled'
  ) {
    if (currentIdx >= 0 && targetIdx < currentIdx) return 'completed';
    if (stageKey === currentPhase) {
      return overallStatus === 'cancelled' ? 'cancelled' : 'failed';
    }
    return 'pending';
  }

  if (overallStatus === 'rolled_back' || overallStatus === 'rolling_back') {
    if (currentIdx >= 0 && targetIdx < currentIdx) return 'completed';
    if (stageKey === currentPhase) return 'failed';
    return 'pending';
  }

  return 'pending';
}

/**
 * Formats an ISO date string into a clean, localized string.
 */
export function formatDateTime(iso: string): string {
  if (!iso) return '—';
  try {
    const d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString([], {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    });
  } catch {
    return iso;
  }
}

/**
 * Calculates human-readable duration between start and finish.
 */
export function formatDuration(start: string, finish?: string): string {
  if (!start) return '—';
  try {
    const s = new Date(start).getTime();
    const f = finish ? new Date(finish).getTime() : Date.now();
    if (isNaN(s) || (finish && isNaN(f))) return '—';
    const totalSec = Math.max(0, Math.round((f - s) / 1000));
    if (totalSec < 60) return `${totalSec}s`;
    const min = Math.floor(totalSec / 60);
    const sec = totalSec % 60;
    return `${min}m ${sec}s`;
  } catch {
    return '—';
  }
}

/**
 * Formats byte size into human readable string.
 */
export function formatBytes(bytes: number): string {
  if (bytes === 0) return '0 B';
  if (!bytes || isNaN(bytes)) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  const i = Math.floor(Math.log(bytes) / Math.log(1024));
  const val = bytes / Math.pow(1024, i);
  return `${val.toFixed(i === 0 ? 0 : 1)} ${units[i] || 'B'}`;
}

/**
 * Truncates an SHA-256 digest for readable compact display.
 */
export function formatChecksum(sha: string): string {
  if (!sha) return '—';
  if (sha.length <= 16) return sha;
  return `${sha.substring(0, 10)}...${sha.substring(sha.length - 6)}`;
}

/**
 * The question to ask before a rollback. It always names the server, because the
 * backend checks the answer for older runs that did not record it.
 */
export function rollbackQuestion(d: DeploymentDTO): Question {
  return {
    title: `Roll back deployment #${d.id}?`,
    lines: [
      `Server: ${d.connectionHost || 'unknown host'}, folder ${d.remoteRoot || '/'}`,
      d.targetRecorded
        ? 'The files from before this run are restored from the local backup, and files the run added are removed.'
        : 'This run is from an older version that did not record its server. Continue only if you are sure it went to the server above.',
    ],
    action: 'Roll back',
    danger: true,
  };
}

/** The question to ask before settling an interrupted run without a rollback. */
export function closeRunQuestion(d: DeploymentDTO): Question {
  if (!d.changedServer)
    return {
      title: `Close deployment #${d.id}?`,
      lines: ['It changed nothing on the server.'],
      action: 'Close run',
    };
  return {
    title: `Close deployment #${d.id} without rolling back?`,
    lines: [
      'The server may hold a mix of old and new files.',
      d.canRollBack
        ? 'You can still roll it back later from History.'
        : 'Check the site, or deploy again to bring it to a known state.',
    ],
    action: 'Close without rollback',
    danger: true,
  };
}

export interface DeploymentProgress {
  text: string;
  done: number;
  total: number;
  bytes: string;
}

const FINISHED: Record<string, string> = {
  'Backup verified': 'Copied',
  'Upload checked': 'Uploaded',
  'Upload verified': 'Replaced',
};

/**
 * Reads the progress from the log, whose lines start with the time and two
 * spaces. Several files move at once, so a file that is still on its way is named
 * rather than the one that finished last.
 */
export function deploymentProgress(
  logs: { line: string }[]
): DeploymentProgress | null {
  const finished = new Set<string>();
  let sending = '';
  let counted: DeploymentProgress | null = null;
  for (let i = logs.length - 1; i >= 0; i--) {
    const line = logs[i].line;
    const begin = /  (?:Uploading|Replacing) (\d+) file\(s\)/.exec(line);
    if (begin) {
      counted ??= { text: '', done: 0, total: Number(begin[1]), bytes: '' };
      break;
    }
    const started = /  Uploading (.+) \(\d+ bytes\)$/.exec(line)?.[1];
    if (started && !sending && !finished.has(started)) sending = started;
    const match =
      /  (Upload checked|Upload verified|Backup verified) (.+) \((\d+)\/(\d+), (?:(\d+)\/)?(\d+) bytes\)$/.exec(
        line
      );
    if (match) {
      finished.add(match[2]);
      counted ??= {
        text: `${FINISHED[match[1]]} ${match[2]}`,
        done: Number(match[3]),
        total: Number(match[4]),
        bytes: match[5]
          ? `, ${formatBytes(Number(match[5]))} of ${formatBytes(Number(match[6]))}`
          : '',
      };
    }
    // Only uploads say when they start.
    if (counted && (sending || (match && match[1] !== 'Upload checked'))) break;
  }
  return counted && sending
    ? { ...counted, text: `Uploading ${sending}` }
    : counted;
}
