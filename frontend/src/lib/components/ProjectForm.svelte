<script lang="ts">
  import { untrack } from 'svelte';
  import { projectSaved } from '../actions';
  import {
    publishCommand,
    publishRuntime,
    readRules,
    RUNTIMES,
  } from '../projectRules';
  import { environmentShort } from '../selectionScope';
  import { addToast, connections } from '../stores';
  import type { ProjectDTO } from '../types';
  import { saveProject, selectDirectory } from '../wailsjs';
  import Dialog from './Dialog.svelte';

  let {
    project,
    onclose,
  }: { project: ProjectDTO | null; onclose: () => void } = $props();
  const id = $props.id();

  const DEFAULTS: Record<string, { build: string; output: string }> = {
    angular: { build: 'npm run build', output: 'dist' },
    dotnet: { build: publishCommand(''), output: 'auto' },
  };

  // A copy, so that a refresh in the background does not undo what was typed.
  const saved = untrack(() => project);
  let name = $state(saved?.name ?? '');
  let projectType = $state(saved?.projectType ?? 'angular');
  let localPath = $state(saved?.localPath ?? '');
  let buildCommand = $state(saved?.buildCommand ?? DEFAULTS.angular.build);
  let outputRelPath = $state(saved?.outputRelPath ?? DEFAULTS.angular.output);
  const rules = readRules(saved?.artifactRulesJson);
  let include = $state(rules.include.join('\n'));
  let exclude = $state(rules.exclude.join('\n'));
  let keep = $state(rules.keep.join('\n'));
  const runtime = $derived(publishRuntime(buildCommand));
  let publishesTo = $state(untrack(() => [...(saved?.connectionIds ?? [])]));
  let saving = $state(false);
  let error = $state('');

  const lines = (text: string) =>
    text
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean);

  function typeChanged() {
    if (saved) return;
    buildCommand = DEFAULTS[projectType].build;
    outputRelPath = DEFAULTS[projectType].output;
  }

  // Each system has its own output folder, so an old folder would be wrong.
  function runtimeChanged(event: Event) {
    const id = (event.currentTarget as HTMLSelectElement).value;
    if (id === 'own') return;
    buildCommand = publishCommand(id);
    outputRelPath = DEFAULTS.dotnet.output;
  }

  async function browse() {
    try {
      const folder = await selectDirectory('Select the project folder');
      if (folder) localPath = folder;
    } catch (cause: any) {
      error = `Could not open the folder picker: ${cause?.message || cause}`;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (saving) return;
    error = '';
    if (!name.trim()) return (error = 'Enter a name.');
    if (!localPath.trim()) return (error = 'Enter the project folder.');
    if (!outputRelPath.trim()) return (error = 'Enter the output folder.');
    saving = true;
    try {
      await saveProject({
        id: saved?.id ?? 0,
        name: name.trim(),
        projectType,
        localPath: localPath.trim(),
        buildCommand: buildCommand.trim(),
        outputRelPath: outputRelPath.trim(),
        artifactRulesJson: JSON.stringify({
          include: lines(include),
          exclude: lines(exclude),
          keep: lines(keep),
        }),
        connectionIds: publishesTo,
      });
      addToast('success', `Project "${name.trim()}" saved`);
      await projectSaved(name.trim(), publishesTo);
      onclose();
    } catch (cause: any) {
      error = cause?.message || String(cause);
    } finally {
      saving = false;
    }
  }
</script>

<Dialog
  title={saved ? `Edit project "${saved.name}"` : 'Add project'}
  busy={saving}
  width={620}
  {onclose}
>
  <form id="{id}-form" onsubmit={save}>
    {#if error}<p class="notice notice-error" role="alert">{error}</p>{/if}
    <div class="fields">
      <label class="field wide"
        ><span>Name</span><input
          class="input"
          bind:value={name}
          data-autofocus
          placeholder="Customer portal"
        /></label
      >
      <label class="field"
        ><span>Type</span><select
          class="input"
          bind:value={projectType}
          onchange={typeChanged}
        >
          <option value="angular">Angular</option>
          <option value="dotnet">.NET</option>
        </select></label
      >
      <div class="field full">
        <label for="{id}-path">Project folder on this PC</label>
        <div class="with-button">
          <input
            id="{id}-path"
            class="input mono"
            bind:value={localPath}
            placeholder="C:\Projects\customer-portal"
          /><button type="button" class="btn" onclick={browse}>Browse…</button>
        </div>
      </div>
      {#if projectType === 'dotnet'}
        <label class="field full"
          ><span>Publish for</span><select
            class="input"
            value={runtime ?? 'own'}
            onchange={runtimeChanged}
          >
            {#each RUNTIMES as option (option.id)}<option value={option.id}
                >{option.label}</option
              >{/each}
            {#if runtime === null}<option value="own"
                >As in the build command below</option
              >{/if}
          </select></label
        >
      {/if}
      <label class="field wide"
        ><span>Build command</span><input
          class="input mono"
          bind:value={buildCommand}
          placeholder="Empty: publish without building"
        /></label
      >
      <label class="field"
        ><span>Output folder</span><input
          class="input mono"
          bind:value={outputRelPath}
        /></label
      >
    </div>
    <p class="hint">
      {#if projectType === 'dotnet'}
        {#if runtime === ''}
          A portable build contains the native files of every system, which can
          take hundreds of MB. Choose the server's system to leave out the
          others.
        {:else if runtime?.startsWith('win-')}
          The server still needs .NET installed. On IIS, choose 32-bit if the
          application pool allows 32-bit applications.
        {:else if runtime}
          The server still needs .NET installed.
        {:else}
          A build command of your own needs the output folder, relative to the
          project folder.
        {/if}
      {:else}
        The output folder holds the finished files, relative to the project
        folder.
      {/if}
    </p>
    {#if $connections.length}
      <fieldset class="field">
        <legend>Published to</legend>
        <div class="choices">
          {#each $connections as connection (connection.id)}
            <label class="check"
              ><input
                type="checkbox"
                value={connection.id}
                bind:group={publishesTo}
              /><span class="ellipsis"
                >{connection.name}{environmentShort(connection.environment)
                  ? `, ${environmentShort(connection.environment)}`
                  : ''}<span class="hint">, {connection.host}</span></span
              ></label
            >
          {/each}
        </div>
      </fieldset>
    {/if}
    <div class="fields halves">
      <label class="field"
        ><span>Only publish these files</span><textarea
          class="input mono"
          rows="4"
          bind:value={include}
          placeholder={'Empty: everything\nwwwroot/**'}
        ></textarea></label
      >
      <label class="field"
        ><span>Never publish these files</span><textarea
          class="input mono"
          rows="4"
          bind:value={exclude}
          placeholder={'**/*.pdb\nmedia'}
        ></textarea></label
      >
    </div>
    <p class="hint">
      One path or pattern per line. Files you never publish also stay as they
      are on the server.
    </p>
    <label class="field"
      ><span>Never delete these files on the server</span><textarea
        class="input mono"
        rows="4"
        bind:value={keep}
        placeholder={'start.sh\nlicenses'}
      ></textarea></label
    >
    <p class="hint">
      Kept even if you choose to delete files that are not in the build. *.sh
      means the server folder itself, **/*.sh all folders. If the build contains
      the file, it is still updated.
    </p>
  </form>
  {#snippet footer()}
    <button type="button" class="btn" disabled={saving} onclick={onclose}
      >Cancel</button
    >
    <button
      type="submit"
      form="{id}-form"
      class="btn btn-primary"
      disabled={saving}>{saving ? 'Saving…' : 'Save'}</button
    >
  {/snippet}
</Dialog>
