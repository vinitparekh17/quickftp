<script lang="ts">
  import { untrack } from 'svelte';
  import { profileSaved } from '../actions';
  import { addToast } from '../stores';
  import type { ProjectDTO } from '../types';
  import { saveProject, selectDirectory } from '../wailsjs';
  import Dialog from './Dialog.svelte';

  let {
    project,
    onclose,
  }: { project: ProjectDTO | null; onclose: () => void } = $props();

  const DEFAULTS: Record<string, { build: string; output: string }> = {
    angular: { build: 'npm run build', output: 'dist' },
    dotnet: { build: 'dotnet publish -c Release', output: 'auto' },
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
  let saving = $state(false);
  let error = $state('');

  function readRules(json: string | undefined) {
    const list = (value: unknown): string[] =>
      Array.isArray(value) ? value : [];
    try {
      const parsed = JSON.parse(json || '{}');
      return { include: list(parsed.include), exclude: list(parsed.exclude) };
    } catch {
      return { include: [], exclude: [] };
    }
  }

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
        }),
      });
      addToast('success', `Project "${name.trim()}" saved`);
      await profileSaved('project', name.trim());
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
  <form id="project-form" onsubmit={save}>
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
        <label for="project-path">Project folder on this PC</label>
        <div class="with-button">
          <input
            id="project-path"
            class="input mono"
            bind:value={localPath}
            placeholder="C:\Projects\customer-portal"
          /><button type="button" class="btn" onclick={browse}>Browse…</button>
        </div>
      </div>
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
        "auto" finds the application and its .NET version. A build command of
        your own needs the output folder, relative to the project folder.
      {:else}
        The output folder holds the finished files, relative to the project
        folder.
      {/if}
    </p>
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
          placeholder={'*.pdb\nmedia'}
        ></textarea></label
      >
    </div>
    <p class="hint">
      One path or pattern per line. Files you never publish also stay as they
      are on the server.
    </p>
  </form>
  {#snippet footer()}
    <button type="button" class="btn" disabled={saving} onclick={onclose}
      >Cancel</button
    >
    <button
      type="submit"
      form="project-form"
      class="btn btn-primary"
      disabled={saving}>{saving ? 'Saving…' : 'Save'}</button
    >
  {/snippet}
</Dialog>
