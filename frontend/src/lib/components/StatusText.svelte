<script lang="ts">
  import { resolveDeploymentStatus } from '../deploymentUtils';
  import { activeDeploymentId, deployStatus, rollingBackId } from '../stores';
  import type { DeploymentDTO } from '../types';
  import Icon from './Icon.svelte';

  let { run }: { run: DeploymentDTO } = $props();
  const status = $derived(
    resolveDeploymentStatus(
      run,
      $activeDeploymentId,
      $deployStatus === 'running',
      $rollingBackId
    )
  );
</script>

<span class="status badge {status.badgeClass.replace('badge-', 'is-')}"
  ><Icon name={status.icon} size={13} spin={status.spin} />{status.label}</span
>
