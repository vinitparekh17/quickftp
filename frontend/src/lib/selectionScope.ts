import type { ConnectionDTO, DeploymentDTO } from './types';

export type HistoryScope = 'project' | 'pair' | 'connection' | 'all';

export function runsInScope(
  runs: DeploymentDTO[],
  scope: HistoryScope,
  projectId: number | null,
  connectionId: number | null
): DeploymentDTO[] {
  return runs.filter(
    (run) =>
      ((scope !== 'project' && scope !== 'pair') ||
        run.projectId === projectId) &&
      ((scope !== 'connection' && scope !== 'pair') ||
        run.connectionId === connectionId)
  );
}

/** What the environment is called on screen. Never guessed from the name. */
export function environmentLabel(environment: string | undefined): string {
  return (
    { dev: 'DEVELOPMENT', test: 'TEST', prod: 'PRODUCTION' }[
      environment || ''
    ] ?? 'Environment not set'
  );
}

export function environmentShort(environment: string | undefined): string {
  return { dev: 'DEV', test: 'TEST', prod: 'PROD' }[environment || ''] ?? '';
}

/** Says how the connection is protected, not whether the server was checked. */
export function securityLabel(
  connection: Pick<ConnectionDTO, 'protocol' | 'tlsVerify'>
): string {
  if (connection.protocol !== 'ftps_explicit') return 'FTP, not encrypted';
  return connection.tlsVerify
    ? 'FTPS, checks the certificate'
    : 'FTPS, does not check the certificate';
}

/** The same in few words, for the target bar. */
export function securityShort(
  connection: Pick<ConnectionDTO, 'protocol' | 'tlsVerify'>
): string {
  if (connection.protocol !== 'ftps_explicit') return 'FTP, not encrypted';
  return connection.tlsVerify ? 'FTPS' : 'FTPS, certificate not checked';
}

/** The keys as the menu writes them, such as Ctrl+Shift+D. */
export function shortcutName(event: {
  key: string;
  code: string;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
}): string {
  if (event.altKey) return '';
  const digit = /^Digit(\d)$/.exec(event.code)?.[1];
  const key =
    digit ?? (event.key.length === 1 ? event.key.toUpperCase() : event.key);
  return `${event.ctrlKey || event.metaKey ? 'Ctrl+' : ''}${event.shiftKey ? 'Shift+' : ''}${key}`;
}
