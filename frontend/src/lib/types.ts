// QuickFTP shared TypeScript types

export interface ConnectionDTO {
  id: number;
  name: string;
  host: string;
  port: number;
  protocol: string; // "ftp" or "ftps_explicit"
  username: string;
  password: string; // only sent when saving, never returned
  remoteRoot: string;
  tlsVerify: boolean;
  createdAt: string;
  environment: string; // "dev", "test", "prod", or empty if not chosen
  /** Empty if these server details were never tested. */
  lastCheckAt?: string;
  /** Empty if that login worked. */
  lastCheckError?: string;
}

export interface ProjectDTO {
  id: number;
  name: string;
  projectType: string; // "angular" or "dotnet"
  localPath: string;
  buildCommand: string;
  outputRelPath: string;
  artifactRulesJson: string;
  /** Changed with linkConnection; saveProject ignores them. */
  connectionIds: number[];
}

export interface DeploymentDTO {
  id: number;
  projectId: number;
  projectName?: string;
  projectType?: string;
  connectionId: number;
  connectionName?: string;
  connectionHost?: string;
  connectionPort?: number;
  remoteRoot?: string;
  buildCommand?: string;
  outputRelPath?: string;
  status: string; // running, completed, failed, rolled_back, cancelled, interrupted
  currentPhase: string;
  backupDir: string;
  errorMessage: string;
  startedAt: string;
  finishedAt: string;
  cancelled?: boolean;
  /** False for older runs; host and folder then show the connection as it is now. */
  targetRecorded?: boolean;
  backupMode?: string;
  deleteExtra?: boolean;
  /** False only if the run is known to have changed nothing on the server. */
  changedServer?: boolean;
  /** Decided by the backend. rollbackBlocked explains a refusal. */
  canRollBack?: boolean;
  rollbackBlocked?: string;
  rollbackStatus?: string; // last attempt: running, completed, failed or empty
  rollbackError?: string;
}

export type DeploymentExecutionStatus =
  | 'queued'
  | 'running'
  | 'completed'
  | 'failed'
  | 'cancelled'
  | 'interrupted'
  | 'rolling_back'
  | 'rolled_back'
  | 'rollback_failed';

export interface DeploymentFileDTO {
  id: number;
  deploymentId: number;
  relativePath: string;
  stage: string;
  status: string;
  sizeBytes: number;
  sha256Local: string;
  errorDetail: string;
  updatedAt: string;
}

export interface DeployOptions {
  backupMode?: 'all' | 'none' | 'without_excluded';
  /** Delete server files that are not in the build. Needs a backup. */
  deleteExtra: boolean;
  iisOfflinePage: string;
  iisShutdownDelay: number; // milliseconds
}

/** A question that must be answered before something happens. */
export interface Question {
  title: string;
  lines: string[];
  action: string; // the button that agrees, named after what it does
  danger?: boolean;
}

export interface RemoteFileDTO {
  path: string;
  size: number;
  sizeKnown: boolean;
  isDir: boolean;
  modified?: string;
}
export interface TransferDTO {
  deploymentId?: number;
  batchId?: string;
  batchName?: string;
  id: string;
  direction: string;
  connectionId: number;
  connectionName: string;
  remotePath: string;
  localPath: string;
  status: string;
  bytes: number;
  total: number;
  startedAt: string;
  finishedAt?: string;
  error?: string;
  verification?: string;
}

export interface ToastMessage {
  id: number;
  type: 'success' | 'error' | 'info';
  message: string;
}

export interface DeployLog {
  stream: string;
  line: string;
}
