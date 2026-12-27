<script lang="ts">
  import { editConnection, editProject } from '../actions';
  import { readRules } from '../projectRules';
  import { environmentLabel, securityLabel } from '../selectionScope';
  import { addToast, deployStatus } from '../stores';
  import type { DeployOptions } from '../types';
  import { startDeploy } from '../wailsjs';
  import {
    focusPane,
    reviewing,
    selectedConnection,
    selectedProject,
    showLiveRun,
  } from '../workspace';

  let backupMode = $state<NonNullable<DeployOptions['backupMode']>>('all');
  let deleteExtra = $state(false);
  let offline = $state(false);
  let offlineSeconds = $state(1.5);
  let offlinePage = $state(
    '<!DOCTYPE html><html><head><title>Maintenance</title></head><body><h1>Maintenance in progress</h1><p>The application is being updated. Please try again shortly.</p></body></html>'
  );
  let starting = $state(false);

  const project = $derived($selectedProject);
  const keep = $derived(readRules(project?.artifactRulesJson).keep);
  const connection = $derived($selectedConnection);
  const folder = $derived(connection?.remoteRoot || '/');

  // Another server needs its own decision about deleting files.
  $effect(() => {
    void connection?.id;
    void project?.id;
    deleteExtra = false;
  });

  async function start() {
    if (!project || !connection || starting || $deployStatus === 'running')
      return;
    starting = true;
    const request = startDeploy(project.name, connection.name, {
      backupMode,
      deleteExtra: deleteExtra && backupMode !== 'none',
      iisOfflinePage:
        project.projectType === 'dotnet' && offline ? offlinePage : '',
      iisShutdownDelay: Math.round((Number(offlineSeconds) || 1.5) * 1000),
    });
    showLiveRun();
    focusPane('detail');
    try {
      await request;
    } catch (cause: any) {
      addToast('error', `Could not start: ${cause?.message || cause}`, 10000);
    } finally {
      starting = false;
    }
  }
</script>

{#if project && connection}
  <div class="scroll review">
    <dl class="facts">
      <dt>From</dt>
      <dd>
        <strong>{project.name}</strong><br /><span class="mono"
          >{project.localPath}</span
        >
      </dd>
      <dt>To</dt>
      <dd>
        <strong>{connection.host}:{connection.port}</strong>, folder
        <strong class="mono">{folder}</strong><br />{connection.name},
        {environmentLabel(connection.environment)}, {securityLabel(connection)}
      </dd>
      <dt>Build</dt>
      <dd>
        <span class="mono">{project.buildCommand || 'No build command'}</span>,
        output <span class="mono">{project.outputRelPath}</span>
      </dd>
    </dl>
    {#if !connection.environment}
      <p class="notice notice-warning">
        This connection has no environment, so it may be a production server.
        <button
          type="button"
          class="link"
          onclick={() => editConnection(connection.id)}>Set it…</button
        >
      </p>
    {/if}

    <label class="field"
      ><span>Backup before the change</span><select
        class="input"
        data-focus
        bind:value={backupMode}
      >
        <option value="all">All files on the server</option>
        <option value="without_excluded"
          >All files, except those the project never publishes</option
        >
        <option value="none">No backup</option>
      </select></label
    >
    {#if backupMode === 'none'}
      <p class="notice notice-warning">
        Without a backup this deployment cannot be rolled back.
      </p>
    {/if}

    <label class="check"
      ><input
        type="checkbox"
        bind:checked={deleteExtra}
        disabled={backupMode === 'none'}
      /><span>Delete server files that are not in this build</span></label
    >
    {#if deleteExtra && backupMode !== 'none'}
      <p class="notice notice-error">
        Everything in {folder} that is not in the build is deleted, including uploads.
        Files the project never publishes are kept{#if keep.length}, and so are:
          <span class="mono">{keep.join(', ')}</span>{:else}. No other files are
          protected{/if}.
        <button
          type="button"
          class="link"
          onclick={() => editProject(project.id)}>Change…</button
        >
      </p>
    {:else}
      <p class="hint">
        Other files on the server are kept, such as uploads and web.config.
      </p>
    {/if}

    {#if project.projectType === 'dotnet'}
      <label class="check"
        ><input type="checkbox" bind:checked={offline} /><span
          >Take the site offline while files are replaced (IIS, app_offline.htm)</span
        ></label
      >
      {#if offline}
        <div class="indented">
          <label class="field short"
            ><span>Wait before replacing files, in seconds</span><input
              class="input"
              type="number"
              min="0.5"
              step="0.5"
              bind:value={offlineSeconds}
            /></label
          >
          <label class="field"
            ><span>Page shown to visitors</span><textarea
              class="input mono"
              rows="3"
              bind:value={offlinePage}
            ></textarea></label
          >
        </div>
      {/if}
    {/if}

    <details>
      <summary>What happens when you start</summary>
      <ol>
        <li>The project is built on this PC.</li>
        <li>
          {backupMode === 'none'
            ? 'No backup is made.'
            : 'Server files are copied to the backup folder on this PC.'}
        </li>
        <li>
          New files are uploaded under temporary names, read back and compared.
        </li>
        <li>
          Each old file is deleted and the new one renamed, so a file is missing
          for a moment while it is replaced.
        </li>
      </ol>
    </details>
  </div>
  <footer class="pane-footer">
    <span class="hint">Nothing has been sent to the server yet.</span>
    <button
      type="button"
      class="btn"
      disabled={starting}
      onclick={() => {
        $reviewing = false;
        focusPane('detail');
      }}>Cancel</button
    >
    <button
      type="button"
      class="btn btn-primary"
      disabled={starting || $deployStatus === 'running'}
      onclick={start}>Start deployment</button
    >
  </footer>
{:else}
  <div class="empty">Select a project and a connection.</div>
{/if}
