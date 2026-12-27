// What is selected and which parts of the window are open.
import { tick } from 'svelte';
import { derived, get, writable, type Writable } from 'svelte/store';
import { selectDeployment } from './deploymentSelection';
import { runsInScope, type HistoryScope } from './selectionScope';
import {
  activeDeployment,
  addToast,
  connections,
  deploymentHistory,
  latestDeployments,
  pendingDeployments,
  projects,
} from './stores';
import type { DeploymentDTO, Question } from './types';
import {
  getConnections,
  getDeployment,
  getDeploymentHistory,
  getLatestDeployments,
  getPendingDeployments,
  getProjectDeployments,
  getProjects,
} from './wailsjs';

export type DetailTab = 'summary' | 'files' | 'log' | 'server';
export type DockTab = 'output' | 'transfers' | 'log';
export type PaneName = 'projects' | 'connections' | 'history' | 'detail';
export type OpenDialog =
  | { kind: 'project'; id: number }
  | { kind: 'connection'; id: number }
  | { kind: 'options' | 'shortcuts' | 'about' };
export interface MenuItem {
  label: string;
  run: () => void;
  shortcut?: string;
  disabled?: boolean;
  danger?: boolean;
  separated?: boolean;
}

export const HISTORY_LIMIT = 200;

function remembered<T>(key: string, initial: T): Writable<T> {
  let value = initial;
  try {
    const saved = localStorage.getItem(key);
    if (saved !== null) value = JSON.parse(saved);
  } catch {
    // Start with the default if the saved value is unreadable.
  }
  const store = writable(value);
  store.subscribe((next) => localStorage.setItem(key, JSON.stringify(next)));
  return store;
}

export const DEFAULT_LAYOUT = {
  top: 158, // height of Projects and Connections
  dock: 190,
  topSplit: 0.5, // share of the width left of the divider
  mainSplit: 0.36,
};

export const selectedProjectId = remembered<number | null>(
  'quickftp.project',
  null
);
export const selectedConnectionId = remembered<number | null>(
  'quickftp.connection',
  null
);
/** Zero selects this session's live attempt, before and after it has an ID. */
export const selectedRunId = writable<number | null>(null);
export const historyScope = remembered<HistoryScope>(
  'quickftp.historyScope',
  'project'
);
export const layout = remembered('quickftp.layout', DEFAULT_LAYOUT);
export const dockOpen = remembered('quickftp.dockOpen', false);
export const dockTab = remembered<DockTab>('quickftp.dockTab', 'output');
export const detailTab = writable<DetailTab>('summary');
export const reviewing = writable(false);
export const maximised = writable(false);
export const loadingWorkspace = writable(true);
export const openDialog = writable<OpenDialog | null>(null);
export const contextMenu = writable<{
  x: number;
  y: number;
  label: string;
  items: MenuItem[];
} | null>(null);

export const selectedProject = derived(
  [projects, selectedProjectId],
  ([all, id]) => all.find((item) => item.id === id) ?? null
);
export const selectedConnection = derived(
  [connections, selectedConnectionId],
  ([all, id]) => all.find((item) => item.id === id) ?? null
);
export const selectedRun = derived(
  [selectedRunId, deploymentHistory, activeDeployment],
  ([id, history, live]) => selectDeployment(id, history, live)
);
export const historyRuns = derived(
  [deploymentHistory, historyScope, selectedProjectId, selectedConnectionId],
  ([runs, scope, projectId, connectionId]) =>
    runsInScope(runs, scope, projectId, connectionId)
);

/** Shows a question in the window and resolves with the answer. */
export const question = writable<
  (Question & { answer: (agreed: boolean) => void }) | null
>(null);
export function ask(q: Question): Promise<boolean> {
  return new Promise((resolve) =>
    question.set({
      ...q,
      answer: (agreed) => {
        question.set(null);
        resolve(agreed);
      },
    })
  );
}

const reason = (error: any) => error?.message || String(error);

export async function loadProfiles() {
  try {
    const [p, c] = await Promise.all([getProjects(), getConnections()]);
    projects.set(p || []);
    connections.set(c || []);
    if (!get(selectedProject)) selectedProjectId.set(p?.[0]?.id ?? null);
    if (!get(selectedConnection)) selectedConnectionId.set(c?.[0]?.id ?? null);
  } catch (error) {
    addToast(
      'error',
      `Could not load projects and connections: ${reason(error)}`
    );
  }
}

let runGeneration = 0;
export async function loadRuns() {
  const generation = ++runGeneration;
  const projectId = get(selectedProjectId);
  const wanted = get(selectedRunId);
  try {
    const [recent, scoped, latest, pending] = await Promise.all([
      getDeploymentHistory(HISTORY_LIMIT),
      projectId ? getProjectDeployments(projectId, HISTORY_LIMIT) : [],
      getLatestDeployments(),
      getPendingDeployments(),
    ]);
    const all = new Map<number, DeploymentDTO>();
    for (const run of [...(recent || []), ...scoped, ...(pending || [])])
      all.set(run.id, run);
    if (wanted && !all.has(wanted)) {
      const run = await getDeployment(wanted).catch(() => null);
      if (run) all.set(run.id, run);
    }
    // A newer request already has fresher answers.
    if (generation !== runGeneration) return;
    deploymentHistory.set([...all.values()].sort((a, b) => b.id - a.id));
    latestDeployments.set(latest || []);
    pendingDeployments.set(pending || []);
  } catch (error) {
    if (generation === runGeneration)
      addToast('error', `Could not load the history: ${reason(error)}`);
  }
}

export async function loadWorkspace() {
  await loadProfiles();
  await loadRuns();
  if (get(selectedRunId) === null) selectNewestRun();
  loadingWorkspace.set(false);
}

export function selectNewestRun() {
  selectedRunId.set(get(historyRuns)[0]?.id ?? null);
}

export async function selectProject(id: number) {
  if (get(selectedProjectId) === id) return;
  selectedProjectId.set(id);
  selectNewestRun();
  await loadRuns();
  if (get(selectedProjectId) === id && get(selectedRunId) === null)
    selectNewestRun();
}

export function selectConnection(id: number) {
  selectedConnectionId.set(id);
  const scope = get(historyScope);
  if (scope === 'pair' || scope === 'connection') selectNewestRun();
}

export function showRun(run: DeploymentDTO) {
  selectedProjectId.set(run.projectId);
  selectedConnectionId.set(run.connectionId);
  selectedRunId.set(run.id);
  reviewing.set(false);
  detailTab.set('summary');
  void loadRuns();
}

export function showLiveRun() {
  const live = get(activeDeployment);
  if (!live) return addToast('info', 'No deployment has run since the start.');
  if (live.projectId) selectedProjectId.set(live.projectId);
  if (live.connectionId) selectedConnectionId.set(live.connectionId);
  selectedRunId.set(0);
  reviewing.set(false);
  detailTab.set('summary');
}

export function showDock(tab: DockTab) {
  dockTab.set(tab);
  dockOpen.set(true);
}

export function focusPane(name: PaneName) {
  const focus = () => {
    const target = document.querySelector<HTMLElement>(
      `[data-pane="${name}"] [data-focus]`
    );
    target?.focus();
  };
  focus();
  // What the pane shows may only change with the next update.
  void tick().then(focus);
}
