<script lang="ts">
  import {
    editProject,
    importProfileOf,
    projectMenu,
    removeProject,
  } from '../actions';
  import { resolveDeploymentStatus } from '../deploymentUtils';
  import { getProjectIcon } from '../icons';
  import { linkedConnections } from '../projectLinks';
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
  import { selectedProjectId, selectProject } from '../workspace';
  import Icon from './Icon.svelte';
  import Picker from './Picker.svelte';

  let { onclose }: { onclose: (returnFocus: boolean) => void } = $props();

  /** The connections of a project with the result of the newest run on each. */
  const targets = (project: ProjectDTO) =>
    linkedConnections(project, $connections).map((connection) => {
      const run = $latestDeployments.find(
        (item) =>
          item.projectId === project.id && item.connectionId === connection.id
      );
      return {
        ...connection,
        status:
          run &&
          resolveDeploymentStatus(
            run,
            $activeDeploymentId,
            $deployStatus === 'running',
            $rollingBackId
          ),
      };
    });
  const all = $derived(new Map($projects.map((p) => [p.id, targets(p)])));
</script>

<Picker
  label="Find a project"
  groups={[{ rows: $projects }]}
  selectedId={$selectedProjectId}
  describe={(project) => project.name}
  onpick={(project) => selectProject(project.id)}
  onedit={(project) => editProject(project.id)}
  ondelete={removeProject}
  menu={projectMenu}
  empty="No projects yet."
  {onclose}
>
  {#snippet row(project)}
    <Icon name={getProjectIcon(project.projectType)} size={15} />
    <span class="ellipsis grow">{project.name}</span>
    {#each all.get(project.id)?.slice(0, 3) as target (target.id)}
      <span
        class="target-result"
        title="{target.name}, {target.host}: {target.status
          ? `last deployment ${target.status.label}`
          : 'never deployed'}"
        ><span class="environment is-{target.environment || 'unset'}"
          >{environmentShort(target.environment) || 'NOT SET'}</span
        >{#if target.status}<span
            class={target.status.badgeClass.replace('badge-', 'is-')}
            ><Icon
              name={target.status.icon}
              size={13}
              spin={target.status.spin}
              title={target.status.label}
            /></span
          >{/if}</span
      >
    {:else}
      <span class="hint">No connection</span>
    {/each}
    {#if (all.get(project.id)?.length ?? 0) > 3}<span class="hint"
        >+{(all.get(project.id)?.length ?? 0) - 3}</span
      >{/if}
  {/snippet}
  {#snippet footer()}
    <button
      type="button"
      class="btn btn-quiet"
      title="Ctrl+N"
      onclick={() => {
        onclose(true);
        editProject(0);
      }}><Icon name="plus" size={14} />Add project…</button
    >
    <button
      type="button"
      class="btn btn-quiet"
      onclick={() => {
        onclose(true);
        void importProfileOf('project');
      }}>Import…</button
    >
  {/snippet}
</Picker>
