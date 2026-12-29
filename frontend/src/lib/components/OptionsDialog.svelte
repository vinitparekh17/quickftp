<script lang="ts">
  import { onMount } from 'svelte';
  import { addToast } from '../stores';
  import { getSettings, saveSettings, selectDirectory } from '../wailsjs';
  import Dialog from './Dialog.svelte';

  let { onclose }: { onclose: () => void } = $props();
  const id = $props.id();

  let settings: Awaited<ReturnType<typeof getSettings>> | null = $state(null);
  let saving = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      settings = await getSettings();
    } catch (cause: any) {
      error = `Could not load the options: ${cause?.message || cause}`;
    }
  });

  async function browse(field: 'backupDir' | 'downloadDir', title: string) {
    try {
      const folder = await selectDirectory(title);
      if (folder && settings) settings[field] = folder;
    } catch (cause: any) {
      error = `Could not open the folder picker: ${cause?.message || cause}`;
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (saving || !settings) return;
    saving = true;
    error = '';
    try {
      await saveSettings($state.snapshot(settings));
      addToast('success', 'Options saved');
      onclose();
    } catch (cause: any) {
      error = cause?.message || String(cause);
    } finally {
      saving = false;
    }
  }
</script>

<Dialog title="Options" busy={saving} {onclose}>
  {#if error}<p class="notice notice-error" role="alert">{error}</p>{/if}
  {#if settings}
    <form id="{id}-form" onsubmit={save}>
      <div class="field">
        <label for="{id}-backup">Backup folder on this PC</label>
        <div class="with-button">
          <input
            id="{id}-backup"
            class="input mono"
            data-autofocus
            bind:value={settings.backupDir}
          /><button
            type="button"
            class="btn"
            onclick={() => browse('backupDir', 'Select the backup folder')}
            >Browse…</button
          >
        </div>
      </div>
      <p class="hint">
        For new deployments. Existing backups stay where they are.
      </p>
      <div class="field">
        <label for="{id}-download">Download folder</label>
        <div class="with-button">
          <input
            id="{id}-download"
            class="input mono"
            bind:value={settings.downloadDir}
          /><button
            type="button"
            class="btn"
            onclick={() => browse('downloadDir', 'Select the download folder')}
            >Browse…</button
          >
        </div>
      </div>
      <div class="fields halves">
        <label class="field"
          ><span>When an uploaded file exists on the server</span><select
            class="input"
            bind:value={settings.uploadConflict}
          >
            <option value="Ask">Ask</option>
            <option value="Skip">Keep the file on the server</option>
            <option value="Rename">Upload under a new name</option>
            <option value="Overwrite">Replace the file on the server</option>
          </select></label
        >
        <label class="field"
          ><span>When a downloaded file exists on this PC</span><select
            class="input"
            bind:value={settings.downloadConflict}
          >
            <option value="Ask">Ask</option>
            <option value="Skip">Keep the file on this PC</option>
            <option value="Rename">Download under a new name</option>
            <option value="Overwrite">Replace the file on this PC</option>
          </select></label
        >
        <label class="field"
          ><span>Transfers at the same time</span><select
            class="input"
            bind:value={settings.maxConcurrent}
          >
            {#each [1, 2, 3, 4, 5] as n}<option value={n}>{n}</option>{/each}
          </select></label
        >
      </div>
    </form>
  {/if}
  {#snippet footer()}
    <button type="button" class="btn" disabled={saving} onclick={onclose}
      >Cancel</button
    >
    <button
      type="submit"
      form="{id}-form"
      class="btn btn-primary"
      disabled={saving || !settings}>{saving ? 'Saving…' : 'Save'}</button
    >
  {/snippet}
</Dialog>
