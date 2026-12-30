// Everything the user can do from a menu, a button or the keyboard.
import { get, writable } from 'svelte/store';
import { closeRunQuestion, rollbackQuestion } from './deploymentUtils';
import { transferProfile } from './profileBackup';
import {
  addToast,
  connections,
  deployLogs,
  deployStatus,
  pendingDeployments,
  prepared,
  preparing,
  projects,
  rollingBackId,
} from './stores';
import type { ConnectionDTO, DeploymentDTO, ProjectDTO } from './types';
import {
  cancelDeploy,
  clearDeploymentLogs,
  closeInterruptedDeployment,
  deleteConnection,
  deleteProject,
  discardReview,
  exportData,
  importData,
  linkConnection,
  openBackupFolder,
  rollbackDeployment,
  testConnection,
} from './wailsjs';
import {
  ask,
  detailTab,
  focusPane,
  followProject,
  loadProfiles,
  loadRuns,
  openDialog,
  openPicker,
  reviewing,
  selectConnection,
  selectedConnection,
  selectedConnectionId,
  selectedProject,
  selectedProjectId,
  selectProject,
  showLiveRun,
  type MenuItem,
  type PickerName,
} from './workspace';

export const testingId = writable<number | null>(null);
/** Changes when all logs are deleted, so that an open log is read again. */
export const logsDeleted = writable(0);

const reason = (error: any) => error?.message || String(error);

/** Runs an action and reports a failure instead of losing it. */
export async function attempt(what: string, action: () => Promise<unknown>) {
  try {
    await action();
    return true;
  } catch (error) {
    addToast('error', `${what}: ${reason(error)}`, 10000);
    return false;
  }
}

export const editProject = (id: number) =>
  openDialog.set({ kind: 'project', id });
export const editConnection = (id: number) =>
  openDialog.set({ kind: 'connection', id });

/** Opens the list of projects or connections in the target bar. */
export function choose(what: PickerName) {
  // The bar belongs to the running deployment until that has finished.
  if (get(deployStatus) === 'running')
    return addToast(
      'info',
      'You can choose another target when the deployment has finished.'
    );
  openPicker.update((open) => (open?.what === what ? null : { what }));
}

/** Chooses a connection and links it to the project if it is not linked yet. */
export async function useConnection(connection: ConnectionDTO) {
  const project = get(selectedProject);
  selectConnection(connection.id);
  if (!project || project.connectionIds.includes(connection.id)) return;
  await attempt('Could not link the connection', () =>
    linkConnection(project.id, connection.id, true)
  );
  await loadProfiles();
}

export async function unlink(project: ProjectDTO, connection: ConnectionDTO) {
  const done = await attempt('Could not remove the link', () =>
    linkConnection(project.id, connection.id, false)
  );
  if (!done) return;
  await loadProfiles();
  if (
    get(selectedProjectId) === project.id &&
    get(selectedConnectionId) === connection.id
  )
    followProject();
}

export async function removeProject(project: ProjectDTO) {
  const agreed = await ask({
    title: `Delete project "${project.name}"?`,
    lines: [
      'Only the settings in QuickFTP are deleted. Your source files and the server are not touched.',
    ],
    action: 'Delete project',
    danger: true,
  });
  if (!agreed) return;
  if (await attempt('Could not delete', () => deleteProject(project.id)))
    addToast('success', `Project "${project.name}" deleted`);
  await loadProfiles();
  await loadRuns();
}

export async function removeConnection(connection: ConnectionDTO) {
  const agreed = await ask({
    title: `Delete connection "${connection.name}"?`,
    lines: ['Its saved password is deleted too. The server is not touched.'],
    action: 'Delete connection',
    danger: true,
  });
  if (!agreed) return;
  if (await attempt('Could not delete', () => deleteConnection(connection.id)))
    addToast('success', `Connection "${connection.name}" deleted`);
  await loadProfiles();
}

export async function testLogin(connection: ConnectionDTO) {
  if (get(testingId) !== null) return;
  testingId.set(connection.id);
  try {
    await testConnection(connection);
    addToast(
      'success',
      `${connection.name}: login works. The folder and write access were not checked.`
    );
  } catch (error) {
    addToast('error', `${connection.name}: ${reason(error)}`, 10000);
  } finally {
    testingId.set(null);
    await loadProfiles();
  }
}

export function review(projectId?: number, connectionId?: number) {
  if (get(preparing)) {
    showLiveRun();
    return focusPane('detail');
  }
  if (projectId) void selectProject(projectId);
  if (connectionId) selectConnection(connectionId);
  if (get(deployStatus) === 'running')
    return addToast('info', 'Wait until the running deployment has finished.');
  if (!get(selectedProject)) return choose('project');
  if (!get(selectedConnection)) return choose('connection');
  reviewing.set(true);
  focusPane('detail');
}

/** Leaves the review. What was prepared must be prepared again after that. */
export function closeReview() {
  const waiting = get(prepared);
  if (waiting) void discardReview(waiting.id).catch(() => {});
  prepared.set(null);
  reviewing.set(false);
  focusPane('detail');
}

export function browseServer() {
  if (!get(selectedConnection)) return choose('connection');
  reviewing.set(false);
  detailTab.set('server');
  focusPane('detail');
}

export async function cancelRun() {
  if (get(deployStatus) !== 'running')
    return addToast('info', 'No deployment is running.');
  const onlyPrepares = get(preparing);
  if ((await attempt('Could not cancel', cancelDeploy)) && !onlyPrepares)
    addToast(
      'info',
      'Stopping. A file that is being replaced right now is finished first.'
    );
}

export async function rollBack(run: DeploymentDTO) {
  if (!(await ask(rollbackQuestion(run)))) return;
  rollingBackId.set(run.id);
  try {
    await rollbackDeployment(run.id, run.connectionHost ?? '');
    addToast('success', `Deployment #${run.id} rolled back`);
  } catch (error) {
    addToast('error', `Rollback failed: ${reason(error)}`, 12000);
  } finally {
    rollingBackId.set(null);
    await loadRuns();
  }
}

export async function closeRun(run: DeploymentDTO) {
  if (!(await ask(closeRunQuestion(run)))) return;
  if (
    await attempt('Could not close', () => closeInterruptedDeployment(run.id))
  )
    addToast('success', `Deployment #${run.id} closed`);
  await loadRuns();
}

export async function deleteAllLogs() {
  if (get(deployStatus) === 'running')
    return addToast('info', 'Wait until the running deployment has finished.');
  const agreed = await ask({
    title: 'Delete the logs of all deployments?',
    lines: ['The history, the lists of files and the backups are kept.'],
    action: 'Delete logs',
    danger: true,
  });
  if (!agreed) return;
  if (
    await attempt('Could not delete the logs', () => clearDeploymentLogs(0))
  ) {
    deployLogs.set([]);
    logsDeleted.update((n) => n + 1);
    addToast('success', 'The logs of all deployments were deleted');
  }
}

export const openBackup = (run: DeploymentDTO) =>
  attempt('Could not open the backup', () => openBackupFolder(run.id));

export async function copyText(text: string, what: string) {
  if (!text) return addToast('info', 'There is nothing to copy.');
  if (
    await attempt('Could not copy', () => navigator.clipboard.writeText(text))
  )
    addToast('success', `${what} copied`);
}

export const importProfileOf = (kind: 'project' | 'connection') =>
  transferProfile(kind, loadProfiles);
export const exportProfileOf = (kind: 'project' | 'connection', id: number) =>
  transferProfile(kind, loadProfiles, id);

export async function exportAll() {
  await attempt('Could not export', async () => {
    if (await exportData())
      addToast('success', 'Data exported. Passwords are not included.');
  });
}

export async function importAll() {
  const agreed = await ask({
    title: 'Import connections, projects and options?',
    lines: [
      'Profiles you already have are kept if a name matches. Your options are replaced.',
      'Check the build commands and folders of imported projects before you deploy: a build command runs on this PC.',
    ],
    action: 'Choose file…',
  });
  if (!agreed) return;
  await attempt('Could not import', async () => {
    const result = await importData();
    if (!result) return;
    await loadProfiles();
    addToast(
      'success',
      `Imported ${result.connections} connections and ${result.projects} projects; ${result.skipped} existing kept.${result.connections ? ' Enter the passwords of the new connections.' : ''}`,
      10000
    );
  });
}

export function projectMenu(project: ProjectDTO): MenuItem[] {
  return [
    { label: 'Review deployment…', run: () => review(project.id) },
    {
      label: 'Edit…',
      shortcut: 'F2',
      run: () => editProject(project.id),
      separated: true,
    },
    { label: 'Export…', run: () => exportProfileOf('project', project.id) },
    {
      label: 'Delete…',
      shortcut: 'Del',
      run: () => removeProject(project),
      danger: true,
      separated: true,
    },
  ];
}

export function connectionMenu(connection: ConnectionDTO): MenuItem[] {
  const project = get(selectedProject);
  return [
    {
      label: 'Review deployment…',
      run: () => {
        void useConnection(connection);
        review();
      },
    },
    {
      label: 'Browse server files',
      run: () => {
        void useConnection(connection);
        browseServer();
      },
    },
    {
      label: 'Test login',
      run: () => testLogin(connection),
      staysOpen: true,
      disabled: get(testingId) !== null,
    },
    {
      label: 'Edit…',
      shortcut: 'F2',
      run: () => editConnection(connection.id),
      separated: true,
    },
    {
      label: 'Export…',
      run: () => exportProfileOf('connection', connection.id),
    },
    ...(project?.connectionIds.includes(connection.id)
      ? [
          {
            label: `Remove from ${project.name}`,
            run: () => unlink(project, connection),
            separated: true,
          },
        ]
      : []),
    {
      label: 'Delete…',
      shortcut: 'Del',
      run: () => removeConnection(connection),
      danger: true,
      separated: !project?.connectionIds.includes(connection.id),
    },
  ];
}

export function runMenu(run: DeploymentDTO): MenuItem[] {
  const interrupted = get(pendingDeployments).some((p) => p.id === run.id);
  const busy = get(deployStatus) === 'running' || get(rollingBackId) !== null;
  return [
    {
      label: 'Deploy again…',
      disabled: busy,
      run: () => review(run.projectId, run.connectionId),
    },
    {
      label: 'Open backup folder',
      disabled: !run.backupDir,
      run: () => openBackup(run),
    },
    ...(interrupted
      ? [{ label: 'Close run…', disabled: busy, run: () => closeRun(run) }]
      : []),
    {
      label: 'Roll back…',
      disabled: busy || !run.canRollBack,
      danger: true,
      separated: true,
      run: () => rollBack(run),
    },
  ];
}

/** Selects a project that has just been saved and links it to its connections. */
export async function projectSaved(name: string, wanted: number[]) {
  await loadProfiles();
  const saved = get(projects).find((item) => item.name === name);
  if (!saved) return;
  const changed = [
    ...wanted.filter((id) => !saved.connectionIds.includes(id)),
    ...saved.connectionIds.filter((id) => !wanted.includes(id)),
  ];
  for (const id of changed)
    await attempt('Could not change the connections', () =>
      linkConnection(saved.id, id, wanted.includes(id))
    );
  if (changed.length) await loadProfiles();
  if (get(selectedProjectId) !== saved.id) return void selectProject(saved.id);
  if (!wanted.includes(get(selectedConnectionId) ?? -1)) followProject();
}

/** Selects a connection that has just been added. */
export async function connectionSaved(name: string, forProject: boolean) {
  await loadProfiles();
  const saved = get(connections).find((item) => item.name === name);
  if (!saved || (get(selectedProject) && !forProject)) return;
  await useConnection(saved);
}
