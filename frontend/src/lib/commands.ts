// The commands of the native menu in menu.go, and their keys. menu_test.go checks
// that both lists agree.
import { get } from 'svelte/store';
import {
  browseServer,
  cancelRun,
  deleteAllLogs,
  editConnection,
  editProject,
  exportAll,
  exportProfileOf,
  importAll,
  importProfileOf,
  openBackup,
  removeConnection,
  removeProject,
  review,
  rollBack,
  testLogin,
} from './actions';
import { shortcutName } from './selectionScope';
import { addToast } from './stores';
import type { ConnectionDTO, DeploymentDTO, ProjectDTO } from './types';
import {
  contextMenu,
  DEFAULT_LAYOUT,
  dockOpen,
  focusPane,
  layout,
  loadWorkspace,
  maximised,
  openDialog,
  question,
  selectedConnection,
  selectedProject,
  selectedRun,
  showLiveRun,
  type PaneName,
} from './workspace';

function withProject(action: (project: ProjectDTO) => unknown) {
  const project = get(selectedProject);
  if (project) action(project);
  else addToast('info', 'Select a project first.');
}
function withConnection(action: (connection: ConnectionDTO) => unknown) {
  const connection = get(selectedConnection);
  if (connection) action(connection);
  else addToast('info', 'Select a connection first.');
}
function withRun(action: (run: DeploymentDTO) => unknown) {
  const run = get(selectedRun);
  if (run && run.id > 0) action(run);
  else addToast('info', 'Select a run in History first.');
}

const PANES: PaneName[] = ['projects', 'connections', 'history', 'detail'];
const currentPane = () =>
  document.activeElement?.closest<HTMLElement>('[data-pane]') ?? null;

function findInPane() {
  const pane = currentPane()?.querySelector<HTMLInputElement>('[data-find]')
    ? currentPane()
    : document.querySelector<HTMLElement>('[data-pane="history"]');
  const input = pane?.querySelector<HTMLInputElement>('[data-find]');
  input?.focus();
  input?.select();
}

function cyclePanes(step: number) {
  const visible = PANES.filter((name) =>
    document.querySelector(`[data-pane="${name}"] [data-focus]`)
  );
  const index = visible.indexOf(currentPane()?.dataset.pane as PaneName);
  focusPane(visible[(index + step + visible.length) % visible.length]);
}

const COMMANDS: Record<string, () => unknown> = {
  'import-all': importAll,
  'export-all': exportAll,
  'project-add': () => editProject(0),
  'project-edit': () => withProject((p) => editProject(p.id)),
  'project-import': () => importProfileOf('project'),
  'project-export': () => withProject((p) => exportProfileOf('project', p.id)),
  'project-delete': () => withProject(removeProject),
  'connection-add': () => editConnection(0),
  'connection-edit': () => withConnection((c) => editConnection(c.id)),
  'connection-test': () => withConnection(testLogin),
  'connection-import': () => importProfileOf('connection'),
  'connection-export': () =>
    withConnection((c) => exportProfileOf('connection', c.id)),
  'connection-delete': () => withConnection(removeConnection),
  'server-files': () => browseServer(),
  review: () => review(),
  'show-live': showLiveRun,
  'cancel-deploy': cancelRun,
  rollback: () =>
    withRun((run) =>
      run.canRollBack
        ? rollBack(run)
        : addToast(
            'info',
            `Run #${run.id} cannot be rolled back: ${run.rollbackBlocked || 'only failed, cancelled or interrupted runs can be rolled back'}.`,
            10000
          )
    ),
  'open-backup': () => withRun(openBackup),
  'focus-projects': () => focusPane('projects'),
  'focus-connections': () => focusPane('connections'),
  'focus-history': () => focusPane('history'),
  'focus-detail': () => focusPane('detail'),
  find: findInPane,
  refresh: loadWorkspace,
  'toggle-dock': () => dockOpen.update((open) => !open),
  maximise: () => maximised.update((on) => !on),
  'reset-layout': () => {
    layout.set(DEFAULT_LAYOUT);
    maximised.set(false);
  },
  'delete-logs': deleteAllLogs,
  options: () => openDialog.set({ kind: 'options' }),
  shortcuts: () => openDialog.set({ kind: 'shortcuts' }),
  about: () => openDialog.set({ kind: 'about' }),
};

const SHORTCUTS: Record<string, string> = {
  'Ctrl+N': 'project-add',
  'Ctrl+Shift+N': 'connection-add',
  'Ctrl+B': 'server-files',
  'Ctrl+Shift+D': 'review',
  'Ctrl+1': 'focus-projects',
  'Ctrl+2': 'focus-connections',
  'Ctrl+3': 'focus-history',
  'Ctrl+4': 'focus-detail',
  'Ctrl+F': 'find',
  F5: 'refresh',
  'Ctrl+J': 'toggle-dock',
  'Ctrl+Shift+M': 'maximise',
  'Ctrl+,': 'options',
  F1: 'shortcuts',
};

export function runCommand(name: string) {
  // A menu click must not change what an open dialog is about.
  if (get(openDialog) || get(question)) return;
  contextMenu.set(null);
  void COMMANDS[name]?.();
}

export function handleKey(event: KeyboardEvent) {
  const keys = shortcutName(event);
  const command = SHORTCUTS[keys];
  const pane = keys === 'F6' ? 1 : keys === 'Shift+F6' ? -1 : 0;
  if (!command && !pane) return;
  event.preventDefault();
  if (event.repeat || get(openDialog) || get(question)) return;
  if (pane) cyclePanes(pane);
  else runCommand(command);
}
