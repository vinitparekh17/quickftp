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
  /** The files on the approved list. Older runs have none. */
  reviewed?: {
    new: number;
    replaced: number;
    deleted: number;
    kept: number;
  } | null;
  commit?: CommitDTO;
  /** Why rules for production did not stop this run, one per line. */
  exceptions?: string;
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

/** The git commit a build comes from. The hash is empty if it is unknown. */
export interface CommitDTO {
  hash: string;
  branch: string;
  subject: string;
  dirty: boolean; // there were changes that are not in the commit
}

/** A prepared deployment. It has changed nothing on the server yet. */
export interface ReviewDTO {
  id: number;
  projectId: number;
  connectionId: number;
  preparedAt: string;
  files: ReviewFileDTO[];
  commit: CommitDTO;
  commitNote: string; // why there is no commit
  /** What was different on the server when an earlier review was started. */
  changes: string[];
}

export interface ReviewFileDTO {
  path: string;
  change: 'new' | 'replaced' | 'extra';
  size: number;
  serverSize: number;
  modified: string;
  /** Only extra files that no rule protects can be deleted. */
  deletable: boolean;
  protected: '' | 'keep' | 'excluded' | 'same_name';
}

/** What the user agreed to after seeing the review. */
export interface ApprovalDTO {
  backupMode: 'all' | 'none' | 'without_excluded';
  /** Delete server files that are not in the build. Needs a backup. */
  deleteExtra: boolean;
  deletes: number; // files that were listed to be deleted
  confirmedName: string; // typed by the user for production
  iisOfflinePage: string;
  iisShutdownDelay: number; // milliseconds
}

/** A rule for production that a connection breaks. */
export interface ProductionRuleDTO {
  key: 'no_backup' | 'plain_ftp' | 'unchecked_certificate';
  text: string;
  /** Empty as long as the rule stops deployments. */
  reason: string;
  recordedAt: string;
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
