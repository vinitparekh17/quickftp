<script lang="ts">
  import { cancelRun, choose, review } from '../actions';
  import { getProjectIcon } from '../icons';
  import { press } from '../press';
  import {
    environmentLabel,
    securityLabel,
    securityShort,
  } from '../selectionScope';
  import {
    activeDeployment,
    connections,
    deployStatus,
    preparing,
    projects,
  } from '../stores';
  import {
    loadingWorkspace,
    openPicker,
    reviewing,
    selectedConnection,
    selectedProject,
    type PickerName,
  } from '../workspace';
  import ConnectionPicker from './ConnectionPicker.svelte';
  import Icon from './Icon.svelte';
  import ProjectPicker from './ProjectPicker.svelte';

  // While a deployment runs, the bar shows its target and not the selection,
  // so that Cancel can never seem to belong to something else.
  const live = $derived($deployStatus === 'running' ? $activeDeployment : null);
  const project = $derived(
    live
      ? $projects.find((item) => item.id === live.projectId)
      : $selectedProject
  );
  const connection = $derived(
    live
      ? $connections.find((item) => item.id === live.connectionId)
      : $selectedConnection
  );
  const projectName = $derived(live?.projectName ?? project?.name);
  const name = $derived(live?.connectionName ?? connection?.name);
  const host = $derived(live?.connectionHost ?? connection?.host);
  const port = $derived(live?.connectionPort ?? connection?.port);
  const folder = $derived(
    (live ? live.remoteRoot : connection?.remoteRoot) || '/'
  );
  const environment = $derived(connection?.environment || '');

  let projectButton: HTMLButtonElement | undefined = $state();
  let connectionButton: HTMLButtonElement | undefined = $state();

  function close(which: PickerName, returnFocus: boolean) {
    if ($openPicker?.what === which) $openPicker = null;
    if (returnFocus)
      (which === 'project' ? projectButton : connectionButton)?.focus();
  }
</script>

<header
  class={['target-bar', { live, 'is-prod': environment === 'prod' }]}
  data-pane="target"
  aria-label="Deployment target"
>
  <div class="target-part project">
    <button
      bind:this={projectButton}
      type="button"
      class="target-button"
      data-focus
      disabled={!!live}
      aria-haspopup="listbox"
      aria-expanded={$openPicker?.what === 'project'}
      title={live ? undefined : 'Choose a project (Ctrl+1)'}
      {...press(() => choose('project'))}
    >
      <span class="target-icon"
        ><Icon
          name={live
            ? 'loader'
            : project
              ? getProjectIcon(project.projectType)
              : 'projects'}
          size={18}
          spin={!!live}
        /></span
      >
      <span class="target-text">
        <strong class="ellipsis"
          >{projectName ??
            ($loadingWorkspace ? '\u00a0' : 'Choose a project')}</strong
        >
        <span class="ellipsis" title={live ? undefined : project?.localPath}
          >{live
            ? $preparing
              ? 'Preparing'
              : 'Deploying'
            : project
              ? `${project.projectType === 'dotnet' ? '.NET' : 'Angular'}, ${project.localPath}`
              : 'The folder that is built'}</span
        >
      </span>
      {#if !live}<Icon name="chevronDown" size={14} />{/if}
    </button>
    {#if $openPicker?.what === 'project'}
      {#key $openPicker}
        <ProjectPicker onclose={(focus) => close('project', focus)} />
      {/key}
    {/if}
  </div>
  <span class="target-arrow"><Icon name="forward" size={15} /></span>
  <div class="target-part connection">
    <button
      bind:this={connectionButton}
      type="button"
      class="target-button"
      disabled={!!live}
      aria-haspopup="listbox"
      aria-expanded={$openPicker?.what === 'connection'}
      title={live ? undefined : 'Choose where it is published (Ctrl+2)'}
      {...press(() => choose('connection'))}
    >
      <span class="target-text">
        <span class="target-name">
          <strong class="ellipsis"
            >{name ??
              ($loadingWorkspace ? '\u00a0' : 'Choose a connection')}</strong
          >
          {#if connection}<span class="environment is-{environment || 'unset'}"
              >{environmentLabel(environment)}</span
            >{/if}
        </span>
        {#if host}
          <span class="target-address">
            <span class="nowrap">{host}:{port}</span>
            <span class="ellipsis" title="Folder {folder}"
              >{folder.startsWith('/') ? folder : `/${folder}`}</span
            >
            {#if connection}<span
                class={[
                  'nowrap',
                  (connection.protocol !== 'ftps_explicit' ||
                    !connection.tlsVerify) &&
                    'is-warning',
                ]}
                title={securityLabel(connection)}
                >{securityShort(connection)}</span
              >{/if}
          </span>
        {:else}
          <span class="ellipsis">The server it is published to</span>
        {/if}
      </span>
      {#if !live}<Icon name="chevronDown" size={14} />{/if}
    </button>
    {#if $openPicker?.what === 'connection'}
      {#key $openPicker}
        <ConnectionPicker onclose={(focus) => close('connection', focus)} />
      {/key}
    {/if}
  </div>
  {#if live}
    <button type="button" class="btn btn-large" onclick={cancelRun}
      ><Icon name="close" size={15} />{$preparing
        ? 'Cancel preparation'
        : 'Cancel deployment'}</button
    >
  {:else if !$reviewing}
    <button
      type="button"
      class="btn btn-large btn-primary"
      title="Ctrl+Shift+D"
      disabled={!$selectedProject || !$selectedConnection}
      {...press(() => review())}>Review deployment…</button
    >
  {/if}
  {#if live}<span class="working" aria-hidden="true"></span>{/if}
</header>
