<script lang="ts">
  import {
    editProject,
    importProfileOf,
    projectMenu,
    removeProject,
  } from '../actions';
  import { resolveDeploymentStatus } from '../deploymentUtils';
  import { getProjectIcon } from '../icons';
  import { environmentShort } from '../selectionScope';
  import {
    activeDeploymentId,
    connections,
    deployStatus,
    latestDeployments,
    projects,
    rollingBackId,
  } from '../stores';
  import type { ProjectDTO } from '../types';
  import {
    focusPane,
    loadingWorkspace,
    selectedProjectId,
    selectProject,
  } from '../workspace';
  import Icon from './Icon.svelte';
  import ListPane from './ListPane.svelte';

  let { collapsed, onexpand }: { collapsed: boolean; onexpand: () => void } =
    $props();

  const all = $derived(new Map($projects.map((p) => [p.id, results(p)])));

  /** The newest run on every connection, newest first. */
  function results(project: ProjectDTO) {
    return $latestDeployments
      .filter((run) => run.projectId === project.id)
      .map((run) => {
        const connection = $connections.find((c) => c.id === run.connectionId);
        const name = run.connectionName || connection?.name || 'Unknown';
        return {
          id: run.connectionId,
          label: environmentShort(connection?.environment) || name,
          name,
          status: resolveDeploymentStatus(
            run,
            $activeDeploymentId,
            $deployStatus === 'running',
            $rollingBackId
          ),
        };
      });
  }
  const type = (project: ProjectDTO) =>
    project.projectType === 'dotnet' ? '.NET' : 'Angular';
</script>

<ListPane
  pane="projects"
  title="Projects"
  rows={$projects}
  selectedId={$selectedProjectId}
  describe={(project) => project.name}
  onselect={(project) => selectProject(project.id)}
  onopen={() => focusPane('history')}
  onedit={(project) => editProject(project.id)}
  ondelete={removeProject}
  menu={projectMenu}
  {collapsed}
  {onexpand}
>
  {#snippet tools()}
    <button
      type="button"
      class="icon-button"
      aria-label="Add project"
      title="Add project (Ctrl+N)"
      onclick={() => editProject(0)}><Icon name="plus" size={15} /></button
    >
  {/snippet}
  {#snippet row(project)}
    <Icon name={getProjectIcon(project.projectType)} size={14} />
    <span class="ellipsis grow name">{project.name}</span>
    {#each all.get(project.id)?.slice(0, 2) as result (result.id)}
      <span
        class="status small {result.status.badgeClass.replace('badge-', 'is-')}"
        title="Last deployment to {result.name}: {result.status.label}"
        ><Icon
          name={result.status.icon}
          size={12}
          spin={result.status.spin}
        /><span class="ellipsis">{result.label}</span>
        {result.status.label}</span
      >
    {:else}
      <span class="hint">Never deployed</span>
    {/each}
    {#if (all.get(project.id)?.length ?? 0) > 2}<span
        class="hint"
        title={all
          .get(project.id)
          ?.slice(2)
          .map((r) => `${r.name}: ${r.status.label}`)
          .join('\n')}>+{(all.get(project.id)?.length ?? 0) - 2}</span
      >{/if}
    <span class="hint column-type">{type(project)}</span>
  {/snippet}
  {#snippet empty()}
    {#if $loadingWorkspace}
      Loading…
    {:else}
      <p>Add the project you want to publish.</p>
      <button
        type="button"
        class="btn btn-primary"
        onclick={() => editProject(0)}>Add project…</button
      >
      <button
        type="button"
        class="btn"
        onclick={() => importProfileOf('project')}>Import…</button
      >
    {/if}
  {/snippet}
</ListPane>
