<script lang="ts">
  import { untrack } from 'svelte';
  import { connectionSaved } from '../actions';
  import { environmentLabel } from '../selectionScope';
  import { addToast } from '../stores';
  import type { ConnectionDTO } from '../types';
  import { saveConnection, testConnection } from '../wailsjs';
  import { loadProfiles, selectedProject } from '../workspace';
  import Dialog from './Dialog.svelte';

  let {
    connection,
    onclose,
  }: { connection: ConnectionDTO | null; onclose: () => void } = $props();
  const id = $props.id();

  // A copy, so that a refresh in the background does not undo what was typed.
  const saved = untrack(() => connection);
  let name = $state(saved?.name ?? '');
  let environment = $state(saved?.environment ?? '');
  let host = $state(saved?.host ?? '');
  let port = $state(saved?.port ?? 21);
  let protocol = $state(saved?.protocol ?? 'ftps_explicit');
  let username = $state(saved?.username ?? '');
  let password = $state('');
  let remoteRoot = $state(saved?.remoteRoot ?? '/');
  let tlsVerify = $state(saved?.tlsVerify ?? true);

  /** A new connection usually belongs to the project that is open. */
  const project = untrack(() => (connection ? null : $selectedProject));
  let forProject = $state(true);

  let busy = $state<'' | 'testing' | 'saving'>('');
  let error = $state('');
  let tested = $state(false);

  /** Takes a pasted address such as ftps://host/folder apart. */
  function splitAddress(): boolean {
    const value = host.trim();
    if (!/^ftps?:\/\//i.test(value)) return true;
    try {
      const url = new URL(value);
      if (
        !url.hostname ||
        url.search ||
        url.hash ||
        url.username ||
        url.password
      )
        throw new Error('not a plain address');
      host = url.hostname;
      if (url.port) port = Number(url.port);
      else if (url.protocol === 'ftps:') port = 990;
      if (url.pathname !== '/') remoteRoot = decodeURIComponent(url.pathname);
      protocol = url.protocol === 'ftps:' ? 'ftps_explicit' : 'ftp';
      return true;
    } catch {
      error =
        'Enter a server name, or an FTP or FTPS address without user name and password.';
      return false;
    }
  }

  const values = (): ConnectionDTO => ({
    id: saved?.id ?? 0,
    name: name.trim(),
    environment,
    host: host.trim(),
    port: Number(port) || 21,
    protocol,
    username: username.trim(),
    password,
    remoteRoot: remoteRoot.trim() || '/',
    tlsVerify,
    createdAt: saved?.createdAt ?? '',
  });

  async function test() {
    error = '';
    tested = false;
    if (!splitAddress()) return;
    if (!host.trim() || !username.trim())
      return (error = 'Enter the server and the user name first.');
    busy = 'testing';
    try {
      await testConnection({ ...values(), name: name.trim() || 'Test' });
      tested = true;
    } catch (cause: any) {
      error = `Login failed: ${cause?.message || cause}`;
    } finally {
      busy = '';
      // A test of the saved details is stored with the connection.
      if (saved) void loadProfiles();
    }
  }

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    error = '';
    if (!splitAddress()) return;
    if (!name.trim()) return (error = 'Enter a name.');
    if (!host.trim()) return (error = 'Enter the server.');
    if (!username.trim()) return (error = 'Enter the user name.');
    if (!saved && !password) return (error = 'Enter the password.');
    busy = 'saving';
    try {
      const next = values();
      await saveConnection(next);
      addToast('success', `Connection "${next.name}" saved`);
      if (saved) await loadProfiles();
      else await connectionSaved(next.name, forProject);
      onclose();
    } catch (cause: any) {
      error = cause?.message || String(cause);
    } finally {
      busy = '';
    }
  }
</script>

<Dialog
  title={saved ? `Edit connection "${saved.name}"` : 'Add connection'}
  busy={busy === 'saving'}
  {onclose}
>
  <form id="{id}-form" onsubmit={save} oninput={() => (tested = false)}>
    {#if error}<p class="notice notice-error" role="alert">{error}</p>{/if}
    {#if tested}<p class="notice notice-success" role="status">
        Login works. The folder and write access were not checked.
      </p>{/if}
    <div class="fields">
      <label class="field wide"
        ><span>Name</span><input
          class="input"
          bind:value={name}
          data-autofocus
          placeholder="Customer portal, live"
        /></label
      >
      <label class="field"
        ><span>Environment</span><select class="input" bind:value={environment}>
          <option value="">Not set</option>
          {#each ['dev', 'test', 'prod'] as option}<option value={option}
              >{environmentLabel(option)}</option
            >{/each}
        </select></label
      >
      <label class="field wide"
        ><span>Server</span><input
          class="input"
          bind:value={host}
          placeholder="ftp.example.com"
        /></label
      >
      <label class="field"
        ><span>Port</span><input
          class="input"
          type="number"
          min="1"
          max="65535"
          bind:value={port}
        /></label
      >
      <label class="field wide"
        ><span>Protocol</span><select class="input" bind:value={protocol}>
          <option value="ftps_explicit"
            >FTPS (port 21 explicit, port 990 implicit)</option
          >
          <option value="ftp">FTP, not encrypted</option>
        </select></label
      >
      <label class="field"
        ><span>Folder on the server</span><input
          class="input mono"
          bind:value={remoteRoot}
          placeholder="/site/wwwroot"
        /></label
      >
      <label class="field wide"
        ><span>User name</span><input
          class="input"
          bind:value={username}
          autocomplete="off"
        /></label
      >
      <label class="field"
        ><span>Password</span><input
          class="input"
          type="password"
          bind:value={password}
          autocomplete="new-password"
          placeholder={saved ? 'Leave empty to keep it' : ''}
        /></label
      >
    </div>
    {#if protocol === 'ftp'}
      <p class="hint is-warning">
        FTP sends the password and all files unencrypted. Use FTPS if the server
        supports it.
      </p>
    {:else}
      <label class="check"
        ><input type="checkbox" bind:checked={tlsVerify} /><span
          >Check the server's certificate. Turn this off only for a self-signed
          certificate you trust.</span
        ></label
      >
    {/if}
    {#if project}
      <label class="check"
        ><input type="checkbox" bind:checked={forProject} /><span
          >Publish {project.name} to this connection</span
        ></label
      >
    {/if}
  </form>
  {#snippet footer()}
    <button type="button" class="btn push" disabled={!!busy} onclick={test}
      >{busy === 'testing' ? 'Testing…' : 'Test login'}</button
    >
    <button
      type="button"
      class="btn"
      disabled={busy === 'saving'}
      onclick={onclose}>Cancel</button
    >
    <button
      type="submit"
      form="{id}-form"
      class="btn btn-primary"
      disabled={!!busy}>{busy === 'saving' ? 'Saving…' : 'Save'}</button
    >
  {/snippet}
</Dialog>
