// Bridge to Wails Go backend
// During development without wails, these use mock data
// In production, these call the real Go backend via wailsjs
//
// Real imports (uncomment when wailsjs bindings are generated):
// import { GetConnections, SaveConnection, DeleteConnection, TestConnection,
//          GetProjects, SaveProject, DeleteProject,
//          PrepareDeploy, StartDeploy, RollbackDeployment, GetDeploymentHistory,
//          GetPendingDeployments, GetDeploymentFiles } from '../../wailsjs/go/main/App';
// import { EventsOn } from '../../wailsjs/runtime/runtime';

import { loadProjectDeployments } from './projectHistory';
import type {
  ConnectionDTO,
  ProjectDTO,
  DeploymentDTO,
  DeploymentFileDTO,
  ApprovalDTO,
  ProductionRuleDTO,
  ReviewDTO,
  ReviewFileDTO,
  RemoteFileDTO,
  TransferDTO,
} from './types';
import { transfers } from './stores';

declare global {
  interface Window {
    go: any;
    runtime: any;
  }
}

// Detect if we're running inside Wails
const isWails = typeof window !== 'undefined' && window.go !== undefined;

// ============================================================
// Mock Data for standalone development
// ============================================================

let mockConnectionId = 3;
let mockProjectId = 3;
let mockDeploymentId = 5;
let mockCancelRequested = false;
let mockSettings = { backupDir: 'C:\\Users\\Public\\QuickFTP\\backups' };

const mockConnections: ConnectionDTO[] = [
  {
    id: 1,
    environment: 'prod',
    name: 'Production Server',
    host: 'ftp.example.com',
    port: 21,
    protocol: 'ftps_explicit',
    username: 'deploy_user',
    password: '',
    remoteRoot: '/var/www/html',
    tlsVerify: true,
    createdAt: '2024-08-15T10:30:00Z',
  },
  {
    id: 2,
    environment: 'test',
    name: 'Staging Server',
    host: 'staging.example.com',
    port: 2121,
    protocol: 'ftp',
    username: 'staging_admin',
    password: '',
    remoteRoot: '/wwwroot',
    tlsVerify: false,
    createdAt: '2024-09-01T14:20:00Z',
  },
  {
    id: 3,
    environment: 'dev',
    name: 'Dev Environment',
    host: '192.168.1.50',
    port: 21,
    protocol: 'ftp',
    username: 'devuser',
    password: '',
    remoteRoot: '/',
    tlsVerify: false,
    createdAt: '2024-10-05T09:00:00Z',
  },
];

const mockProjects: ProjectDTO[] = [
  {
    id: 1,
    name: 'Customer Portal',
    projectType: 'angular',
    localPath: 'C:\\Projects\\customer-portal',
    buildCommand: 'ng build --configuration production',
    outputRelPath: 'dist/customer-portal',
    artifactRulesJson: '',
    connectionIds: [1, 2],
  },
  {
    id: 2,
    name: 'Admin API',
    projectType: 'dotnet',
    localPath: 'C:\\Projects\\admin-api',
    buildCommand: 'dotnet publish -c Release',
    outputRelPath: 'bin/Release/net8.0/publish',
    artifactRulesJson: '{"exclude": ["appsettings.Development.json"]}',
    connectionIds: [1, 3],
  },
  {
    id: 3,
    name: 'Marketing Site',
    projectType: 'angular',
    localPath: 'C:\\Projects\\marketing-site',
    buildCommand: 'npm run build',
    outputRelPath: 'dist/marketing',
    artifactRulesJson: '',
    connectionIds: [2],
  },
];

const mockDeployments: DeploymentDTO[] = [
  {
    id: 1,
    projectId: 1,
    projectName: 'Customer Portal',
    projectType: 'angular',
    connectionId: 1,
    connectionName: 'Production Server',
    connectionHost: 'ftp.example.com',
    remoteRoot: '/var/www/html',
    buildCommand: 'ng build --configuration production',
    outputRelPath: 'dist/customer-portal',
    status: 'completed',
    currentPhase: 'done',
    backupDir: '/backups/20241010_143022',
    errorMessage: '',
    startedAt: '2024-10-10T14:30:22Z',
    finishedAt: '2024-10-10T14:32:45Z',
  },
  {
    id: 2,
    projectId: 2,
    projectName: 'Admin API',
    projectType: 'dotnet',
    connectionId: 1,
    connectionName: 'Production Server',
    connectionHost: 'ftp.example.com',
    remoteRoot: '/var/www/html',
    buildCommand: 'dotnet publish -c Release',
    outputRelPath: 'bin/Release/net8.0/publish',
    status: 'failed',
    currentPhase: 'upload',
    backupDir: '/backups/20241011_091000',
    errorMessage: 'Connection timed out during file upload',
    startedAt: '2024-10-11T09:10:00Z',
    finishedAt: '2024-10-11T09:12:34Z',
  },
  {
    id: 3,
    projectId: 1,
    projectName: 'Customer Portal',
    projectType: 'angular',
    connectionId: 2,
    connectionName: 'Staging Server',
    connectionHost: 'staging.example.com',
    remoteRoot: '/wwwroot',
    buildCommand: 'ng build --configuration production',
    outputRelPath: 'dist/customer-portal',
    status: 'completed',
    currentPhase: 'done',
    backupDir: '/backups/20241012_160000',
    errorMessage: '',
    startedAt: '2024-10-12T16:00:00Z',
    finishedAt: '2024-10-12T16:03:12Z',
  },
  {
    id: 4,
    projectId: 3,
    projectName: 'Marketing Site',
    projectType: 'angular',
    connectionId: 2,
    connectionName: 'Staging Server',
    connectionHost: 'staging.example.com',
    remoteRoot: '/wwwroot',
    buildCommand: 'npm run build',
    outputRelPath: 'dist/marketing',
    status: 'rolled_back',
    currentPhase: 'rollback',
    backupDir: '/backups/20241013_110500',
    errorMessage: 'Build failed: exit code 1',
    startedAt: '2024-10-13T11:05:00Z',
    finishedAt: '2024-10-13T11:06:20Z',
  },
  {
    id: 5,
    projectId: 2,
    projectName: 'Admin API',
    projectType: 'dotnet',
    connectionId: 1,
    connectionName: 'Production Server',
    connectionHost: 'ftp.example.com',
    remoteRoot: '/var/www/html',
    buildCommand: 'dotnet publish -c Release',
    outputRelPath: 'bin/Release/net8.0/publish',
    status: 'completed',
    currentPhase: 'done',
    backupDir: '/backups/20241014_080000',
    errorMessage: '',
    startedAt: '2024-10-14T08:00:00Z',
    finishedAt: '2024-10-14T08:04:10Z',
  },
];

const mockDeploymentFiles: DeploymentFileDTO[] = [
  {
    id: 1,
    deploymentId: 1,
    relativePath: 'index.html',
    stage: 'upload',
    status: 'verified',
    sizeBytes: 4520,
    sha256Local: '',
    errorDetail: '',
    updatedAt: '',
  },
  {
    id: 2,
    deploymentId: 1,
    relativePath: 'main.js',
    stage: 'upload',
    status: 'verified',
    sizeBytes: 245800,
    sha256Local: '',
    errorDetail: '',
    updatedAt: '',
  },
  {
    id: 3,
    deploymentId: 1,
    relativePath: 'styles.css',
    stage: 'upload',
    status: 'verified',
    sizeBytes: 18300,
    sha256Local: '',
    errorDetail: '',
    updatedAt: '',
  },
  {
    id: 4,
    deploymentId: 1,
    relativePath: 'assets/logo.png',
    stage: 'upload',
    status: 'verified',
    sizeBytes: 12400,
    sha256Local: '',
    errorDetail: '',
    updatedAt: '',
  },
];

const mockPendingDeployments: DeploymentDTO[] = [];

// Simulated delay for mock calls
function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// ============================================================
// Connection API
// ============================================================

export async function getConnections(): Promise<ConnectionDTO[]> {
  if (isWails) {
    return await window.go.main.App.GetConnections();
  }
  await delay(200);
  return [...mockConnections];
}

export async function getSettings(): Promise<{
  backupDir: string;
  downloadDir: string;
  downloadConflict: string;
  uploadConflict: string;
  maxConcurrent: number;
}> {
  if (isWails) return await window.go.main.App.GetSettings();
  await delay(80);
  return {
    ...mockSettings,
    downloadDir: '',
    downloadConflict: 'Ask',
    uploadConflict: 'Ask',
    maxConcurrent: 2,
  };
}
export async function saveSettings(settings: {
  backupDir: string;
  downloadDir?: string;
  downloadConflict?: string;
  uploadConflict?: string;
  maxConcurrent?: number;
}): Promise<void> {
  if (isWails) return await window.go.main.App.SaveSettings(settings);
  await delay(100);
  mockSettings = { ...settings };
}
export async function selectDirectory(title: string): Promise<string> {
  if (!isWails) return '';
  return await window.go.main.App.SelectDirectory(title);
}

export async function listRemoteDirectory(
  connectionId: number,
  remotePath: string
): Promise<RemoteFileDTO[]> {
  if (!isWails)
    throw new Error('Remote browsing requires the QuickFTP desktop app');
  return await window.go.main.App.ListRemoteDirectory(connectionId, remotePath);
}

export interface RemoteDeleteItem {
  path: string;
  isDir: boolean;
}

export async function deleteRemoteEntries(
  connectionId: number,
  items: RemoteDeleteItem[]
): Promise<void> {
  if (!isWails)
    throw new Error('Remote file deletion requires the QuickFTP desktop app');
  return await window.go.main.App.DeleteRemoteEntries(connectionId, items);
}

export async function deleteRemoteEntry(
  connectionId: number,
  remotePath: string,
  isDir: boolean
): Promise<void> {
  if (!isWails)
    throw new Error('Remote file deletion requires the QuickFTP desktop app');
  return await window.go.main.App.DeleteRemoteEntry(
    connectionId,
    remotePath,
    isDir
  );
}
export async function queueDownload(
  connectionId: number,
  remotePath: string,
  localPath: string,
  size: number
): Promise<TransferDTO> {
  if (!isWails) throw new Error('Transfers require the QuickFTP desktop app');
  return await window.go.main.App.QueueDownload(
    connectionId,
    remotePath,
    localPath,
    size
  );
}
export async function queueUpload(
  connectionId: number,
  localPath: string,
  remotePath: string
): Promise<TransferDTO> {
  if (!isWails) throw new Error('Transfers require the QuickFTP desktop app');
  return await window.go.main.App.QueueUpload(
    connectionId,
    localPath,
    remotePath
  );
}
export async function queueDownloadDirectory(
  connectionId: number,
  remotePath: string
): Promise<TransferDTO[]> {
  if (!isWails) throw new Error('Transfers require the QuickFTP desktop app');
  return await window.go.main.App.QueueDownloadDirectory(
    connectionId,
    remotePath
  );
}
export async function queueUploadDirectory(
  connectionId: number,
  localPath: string,
  remotePath: string
): Promise<TransferDTO[]> {
  if (!isWails) throw new Error('Transfers require the QuickFTP desktop app');
  return await window.go.main.App.QueueUploadDirectory(
    connectionId,
    localPath,
    remotePath
  );
}
export async function selectFiles(title: string): Promise<string[]> {
  if (!isWails) return [];
  return await window.go.main.App.SelectFiles(title);
}
export async function getTransfers(): Promise<TransferDTO[]> {
  if (!isWails) return [];
  return (await window.go.main.App.GetTransfers()) || [];
}
export async function clearTransferHistory(connectionId = 0): Promise<void> {
  const removed: string[] = isWails
    ? await window.go.main.App.ClearTransferHistory(connectionId)
    : [];
  const ids = new Set(removed);
  transfers.update((items) => items.filter((item) => !ids.has(item.id)));
}
export async function getDeploymentLogs(
  id: number,
  offset = 0,
  limit = 50
): Promise<{
  entries: { id: number; stream: string; line: string; createdAt: string }[];
  total: number;
}> {
  if (!isWails) return { entries: [], total: 0 };
  return await window.go.main.App.GetDeploymentLogs(id, offset, limit);
}
export async function clearDeploymentLogs(id: number): Promise<void> {
  if (isWails) await window.go.main.App.ClearDeploymentLogs(id);
}

export async function cancelTransfer(id: string): Promise<void> {
  if (isWails) return await window.go.main.App.CancelTransfer(id);
}
export async function resolveTransferConflict(
  id: string,
  policy: string
): Promise<void> {
  if (isWails)
    return await window.go.main.App.ResolveTransferConflict(id, policy);
}
export async function retryTransfer(id: string): Promise<void> {
  if (isWails) await window.go.main.App.RetryTransfer(id);
  transfers.update((items) => items.filter((item) => item.id !== id));
}
export async function removeTransfer(id: string): Promise<void> {
  if (isWails) await window.go.main.App.RemoveTransfer(id);
  transfers.update((xs) => xs.filter((x) => x.id !== id));
}

export async function saveConnection(dto: ConnectionDTO): Promise<void> {
  if (isWails) {
    return await window.go.main.App.SaveConnection(dto);
  }
  await delay(300);
  if (dto.id === 0) {
    dto.id = ++mockConnectionId;
    dto.createdAt = new Date().toISOString();
    mockConnections.push({ ...dto });
  } else {
    const idx = mockConnections.findIndex((c) => c.id === dto.id);
    if (idx >= 0) mockConnections[idx] = { ...dto };
  }
}

export async function deleteConnection(id: number): Promise<void> {
  if (isWails) {
    return await window.go.main.App.DeleteConnection(id);
  }
  await delay(200);
  const idx = mockConnections.findIndex((c) => c.id === id);
  if (idx >= 0) mockConnections.splice(idx, 1);
}

export async function testConnection(dto: ConnectionDTO): Promise<void> {
  if (isWails) {
    return await window.go.main.App.TestConnection(dto);
  }
  await delay(1500);
  // Mock: randomly succeed or fail for realism
  if (Math.random() > 0.3) return;
  throw new Error('Mock: connection refused');
}

// ============================================================
// Project API
// ============================================================

export async function getProjects(): Promise<ProjectDTO[]> {
  if (isWails) {
    return await window.go.main.App.GetProjects();
  }
  await delay(200);
  return [...mockProjects];
}

export async function saveProject(dto: ProjectDTO): Promise<void> {
  if (isWails) {
    return await window.go.main.App.SaveProject(dto);
  }
  await delay(300);
  if (dto.id === 0) {
    dto.id = ++mockProjectId;
    mockProjects.push({ ...dto });
  } else {
    const idx = mockProjects.findIndex((p) => p.id === dto.id);
    if (idx >= 0) mockProjects[idx] = { ...dto };
  }
}

/** Adds or removes a connection a project is published to. */
export async function linkConnection(
  projectId: number,
  connectionId: number,
  linked: boolean
): Promise<void> {
  if (isWails)
    return await window.go.main.App.LinkConnection(
      projectId,
      connectionId,
      linked
    );
  const project = mockProjects.find((p) => p.id === projectId);
  if (!project) return;
  project.connectionIds = project.connectionIds.filter(
    (id) => id !== connectionId
  );
  if (linked) project.connectionIds.push(connectionId);
}

export async function deleteProject(id: number): Promise<void> {
  if (isWails) {
    return await window.go.main.App.DeleteProject(id);
  }
  await delay(200);
  const idx = mockProjects.findIndex((p) => p.id === id);
  if (idx >= 0) mockProjects.splice(idx, 1);
}

// ============================================================
// Deployment API
// ============================================================

/** Builds and compares. The result arrives as deploy:prepared. */
export async function prepareDeploy(
  projectName: string,
  connectionName: string
): Promise<void> {
  if (isWails)
    return await window.go.main.App.PrepareDeploy(projectName, connectionName);
  void mockPrepare(projectName, connectionName);
}

/** Carries out a review. Rejects if the backend does not accept the approval. */
export async function startDeploy(
  reviewId: number,
  approval: ApprovalDTO
): Promise<void> {
  if (isWails) return await window.go.main.App.StartDeploy(reviewId, approval);
  void mockDeploy(approval);
}

export async function discardReview(reviewId: number): Promise<void> {
  if (isWails) return await window.go.main.App.DiscardReview(reviewId);
}

/** The rules a connection for production breaks. */
export async function getProductionRules(
  connectionId: number
): Promise<ProductionRuleDTO[]> {
  if (isWails) return await window.go.main.App.GetProductionRules(connectionId);
  const connection = mockConnections.find((c) => c.id === connectionId);
  if (connection?.environment !== 'prod') return [];
  const rule = (key: ProductionRuleDTO['key'], text: string) => ({
    key,
    text,
    reason: mockExceptions.get(`${connectionId}:${key}`) ?? '',
    recordedAt: '2026-11-03T09:00:00Z',
  });
  return [
    ...(connection.protocol === 'ftp'
      ? [
          rule(
            'plain_ftp',
            'plain FTP sends the password and all files unencrypted'
          ),
        ]
      : []),
    rule(
      'no_backup',
      'there is no backup, so the deployment could not be rolled back'
    ),
  ];
}

/** Records why a rule may be broken; an empty reason removes the exception. */
export async function setProductionException(
  connectionId: number,
  rule: string,
  reason: string
): Promise<ProductionRuleDTO[]> {
  if (isWails)
    return await window.go.main.App.SetProductionException(
      connectionId,
      rule,
      reason
    );
  mockExceptions.set(`${connectionId}:${rule}`, reason);
  return getProductionRules(connectionId);
}

const mockExceptions = new Map<string, string>();
let mockReview: ReviewDTO | null = null;

const emit = (name: string, data: unknown) =>
  eventListeners.get(name)?.forEach((listener) => listener(data));

/** Reports some work; false if it was cancelled. */
async function mockWork(steps: [phase: string, line: string][]) {
  mockCancelRequested = false;
  for (const [phase, line] of steps) {
    emit('deploy:phase', { phase });
    emit('deploy:log', { stream: 'stdout', line });
    await delay(350);
    if (mockCancelRequested) {
      emit('deploy:cancelled', { deploymentId: 0, error: 'context canceled' });
      return false;
    }
  }
  return true;
}

async function mockPrepare(project: string, connection: string) {
  emit('deploy:started', { project, connection, preparing: true });
  const done = await mockWork([
    ['build', 'Building…'],
    ['build', 'Initial chunk files | Names | Raw size'],
    ['build', 'main-7KQ2XW.js | main | 245.81 kB'],
    ['build', 'Application bundle generation complete. [8.412 seconds]'],
    ['planning', 'Checking 38 build files'],
    ['discover', 'Reading the server'],
  ]);
  if (!done) return;
  const day = '2026-11-28T10:15:00Z';
  const file = (
    path: string,
    change: ReviewFileDTO['change'],
    size: number,
    serverSize: number,
    protection: ReviewFileDTO['protected'] = ''
  ): ReviewFileDTO => ({
    path,
    change,
    size,
    serverSize,
    modified: change === 'new' ? '' : day,
    deletable: change === 'extra' && !protection,
    protected: protection,
  });
  mockReview = {
    id: ++mockDeploymentId,
    projectId: mockProjects.find((p) => p.name === project)?.id ?? 0,
    connectionId: mockConnections.find((c) => c.name === connection)?.id ?? 0,
    preparedAt: new Date().toISOString(),
    files: [
      file('assets/logo.svg', 'replaced', 5120, 5120),
      file('assets/map.webp', 'new', 88_410, 0),
      file('index.html', 'replaced', 4608, 4590),
      file('main-7KQ2XW.js', 'new', 251_709, 0),
      file('main-3FD81A.js', 'extra', 0, 249_004),
      file('styles-Q1.css', 'replaced', 18_740, 18_122),
      file('uploads/terms.pdf', 'extra', 0, 402_113),
      file('web.config', 'extra', 0, 1290, 'keep'),
    ],
    commit: {
      hash: '8f2c1ab94de07c55a1f0e2b7d3c6981a4be0f217',
      branch: 'main',
      subject: 'Show the map on the contact page',
      dirty: false,
    },
    commitNote: '',
    changes: [],
  };
  emit('deploy:prepared', mockReview);
}

async function mockDeploy(approval: ApprovalDTO) {
  if (!mockReview) return;
  const { projectId, connectionId, commit } = mockReview;
  const project = mockProjects.find((p) => p.id === projectId);
  const connection = mockConnections.find((c) => c.id === connectionId);
  emit('deploy:started', {
    project: project?.name,
    connection: connection?.name,
    preparing: false,
    ...approval,
  });
  const done = await mockWork([
    ['planning', 'Checking the build again'],
    ['discover', 'Reading the server again'],
    ['backup', 'Backup verified index.html (1/2, 4590 bytes)'],
    ['upload', 'Uploading 2 file(s) under temporary names'],
    ['upload', 'Upload checked main-7KQ2XW.js (1/2, 251709/256317 bytes)'],
    ['upload', 'Upload checked index.html (2/2, 256317/256317 bytes)'],
    ['verify_upload', 'Replacing 2 file(s)'],
    [
      'verify_upload',
      'Upload verified main-7KQ2XW.js (1/2, 251709/256317 bytes)',
    ],
    ['verify_upload', 'Upload verified index.html (2/2, 256317/256317 bytes)'],
    ['complete', 'Done'],
  ]);
  if (!done) return;
  const now = new Date().toISOString();
  mockDeployments.unshift({
    id: ++mockDeploymentId,
    projectId,
    projectName: project?.name,
    projectType: project?.projectType,
    connectionId,
    connectionName: connection?.name,
    connectionHost: connection?.host,
    remoteRoot: connection?.remoteRoot,
    buildCommand: project?.buildCommand,
    outputRelPath: project?.outputRelPath,
    status: 'completed',
    currentPhase: 'done',
    backupDir: approval.backupMode === 'none' ? '' : '/backups/mock',
    backupMode: approval.backupMode,
    deleteExtra: approval.deleteExtra,
    reviewed: {
      new: 2,
      replaced: 3,
      deleted: approval.deletes,
      kept: 3 - approval.deletes,
    },
    commit,
    errorMessage: '',
    startedAt: now,
    finishedAt: now,
  });
  emit('deploy:complete', { deploymentId: mockDeploymentId });
}

export async function cancelDeploy(): Promise<void> {
  if (isWails) return await window.go.main.App.CancelDeploy();
  mockCancelRequested = true;
}

export async function rollbackDeployment(
  deploymentId: number,
  confirmedHost: string
): Promise<void> {
  if (isWails) {
    return await window.go.main.App.RollbackDeployment(
      deploymentId,
      confirmedHost
    );
  }
  await delay(2000);
  const dep = mockDeployments.find((d) => d.id === deploymentId);
  if (dep) {
    dep.status = 'rolled_back';
    dep.canRollBack = false;
  }
}

/** Settles an interrupted run without touching the server. */
export async function closeInterruptedDeployment(id: number): Promise<void> {
  if (isWails) return await window.go.main.App.CloseInterruptedDeployment(id);
  const dep = mockDeployments.find((d) => d.id === id);
  if (dep) dep.status = 'failed';
}

export async function getProjectDeployments(
  projectId: number,
  limit = 200
): Promise<DeploymentDTO[]> {
  if (isWails)
    return loadProjectDeployments(window.go.main.App, projectId, limit);
  return mockDeployments
    .filter((run) => run.projectId === projectId)
    .slice(0, limit);
}
export async function getDeploymentHistory(
  limit: number
): Promise<DeploymentDTO[]> {
  if (isWails) {
    return await window.go.main.App.GetDeploymentHistory(limit);
  }
  await delay(200);
  return [...mockDeployments].slice(0, limit);
}

export async function getLatestDeployments(): Promise<DeploymentDTO[]> {
  if (isWails) return await window.go.main.App.GetLatestDeployments();
  const latest = new Map<string, DeploymentDTO>();
  for (const run of [...mockDeployments].sort((a, b) => a.id - b.id))
    latest.set(`${run.projectId}:${run.connectionId}`, run);
  return [...latest.values()].sort((a, b) => b.id - a.id);
}

export async function openBackupFolder(id: number): Promise<void> {
  if (!isWails)
    throw new Error('Opening folders requires the QuickFTP desktop app');
  return await window.go.main.App.OpenBackupFolder(id);
}

export function setWindowTitle(title: string) {
  if (isWails && window.runtime?.WindowSetTitle)
    window.runtime.WindowSetTitle(title);
  else document.title = title;
}

export async function getDeployment(id: number): Promise<DeploymentDTO | null> {
  if (isWails) {
    return await window.go.main.App.GetDeployment(id);
  }
  await delay(100);
  const dep = mockDeployments.find((d) => d.id === id);
  return dep ? { ...dep } : null;
}

export async function getPendingDeployments(): Promise<DeploymentDTO[]> {
  if (isWails) {
    return await window.go.main.App.GetPendingDeployments();
  }
  await delay(100);
  return [...mockPendingDeployments];
}

export async function getDeploymentFiles(
  deploymentId: number,
  stage: string
): Promise<DeploymentFileDTO[]> {
  if (isWails) {
    return await window.go.main.App.GetDeploymentFiles(deploymentId, stage);
  }
  await delay(200);
  return mockDeploymentFiles.filter((f) => f.deploymentId === deploymentId);
}

// ============================================================
// Event System
// ============================================================

type EventCallback = (data: any) => void;
const eventListeners: Map<string, EventCallback[]> = new Map();

export function onEvent(
  eventName: string,
  callback: EventCallback
): () => void {
  if (isWails && window.runtime?.EventsOn) {
    // Use real Wails event system
    return window.runtime.EventsOn(eventName, callback);
  }

  // Mock event system
  if (!eventListeners.has(eventName)) {
    eventListeners.set(eventName, []);
  }
  eventListeners.get(eventName)!.push(callback);

  return () => {
    const listeners = eventListeners.get(eventName);
    if (listeners) {
      const idx = listeners.indexOf(callback);
      if (idx >= 0) listeners.splice(idx, 1);
    }
  };
}

export async function exportData(): Promise<boolean> {
  if (!isWails)
    throw new Error('Data export requires the QuickFTP desktop app');
  return await window.go.main.App.ExportData();
}

export async function importData(): Promise<{
  connections: number;
  projects: number;
  skipped: number;
} | null> {
  if (!isWails)
    throw new Error('Data import requires the QuickFTP desktop app');
  return await window.go.main.App.ImportData();
}

export type ProfileKind = 'project' | 'connection';

export async function exportProfile(
  kind: ProfileKind,
  id: number
): Promise<boolean> {
  if (!isWails)
    throw new Error('Profile export requires the QuickFTP desktop app');
  return await window.go.main.App.ExportProfile(kind, id);
}

export async function importProfile(
  kind: ProfileKind
): Promise<{ skipped: number } | null> {
  if (!isWails)
    throw new Error('Profile import requires the QuickFTP desktop app');
  return await window.go.main.App.ImportProfile(kind);
}

export async function downloadSelection(
  connectionId: number,
  items: { path: string; isDir: boolean; size: number }[]
): Promise<{ queued: number; errors: string[] | null } | null> {
  if (!isWails) throw new Error('Transfers require the QuickFTP desktop app');
  return await window.go.main.App.DownloadSelection(connectionId, items);
}
