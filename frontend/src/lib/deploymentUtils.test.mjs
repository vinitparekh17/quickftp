import assert from 'node:assert/strict';
import {
  resolveDeploymentStatus,
  resolveStageState,
  closeRunQuestion,
  rollbackQuestion,
  skippedStages,
  latestStates,
  deploymentProgress,
  formatDuration,
  formatBytes,
  formatChecksum,
  DEPLOYMENT_STAGES,
} from './deploymentUtils.ts';

// 1. Status Resolution Tests
{
  // Completed run
  const completed = resolveDeploymentStatus(
    {
      id: 1,
      projectId: 1,
      connectionId: 1,
      status: 'completed',
      currentPhase: 'done',
      backupDir: '/backup',
      errorMessage: '',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '2026-10-24T10:02:00Z',
    },
    null,
    false
  );
  assert.equal(completed.key, 'completed');
  assert.equal(completed.label, 'Success');
  assert.equal(completed.badgeClass, 'badge-success');

  // Failed run
  const failed = resolveDeploymentStatus(
    {
      id: 2,
      projectId: 1,
      connectionId: 1,
      status: 'failed',
      currentPhase: 'upload',
      backupDir: '/backup',
      errorMessage: 'Network timeout',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '2026-10-24T10:01:00Z',
    },
    null,
    false
  );
  assert.equal(failed.key, 'failed');
  assert.equal(failed.label, 'Failed');

  // Cancelled run
  const cancelled = resolveDeploymentStatus(
    {
      id: 3,
      projectId: 1,
      connectionId: 1,
      status: 'cancelled',
      currentPhase: 'upload',
      backupDir: '/backup',
      errorMessage: 'context canceled',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '2026-10-24T10:01:00Z',
    },
    null,
    false
  );
  assert.equal(cancelled.key, 'cancelled');
  assert.equal(cancelled.label, 'Cancelled');

  // Interrupted run (status is 'running' in DB, but no active session is running it)
  const interrupted = resolveDeploymentStatus(
    {
      id: 4,
      projectId: 1,
      connectionId: 1,
      status: 'running',
      currentPhase: 'upload',
      backupDir: '/backup',
      errorMessage: '',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '',
    },
    null,
    false
  );
  assert.equal(interrupted.key, 'interrupted');
  assert.equal(interrupted.label, 'Interrupted');

  // Actively running run
  const running = resolveDeploymentStatus(
    {
      id: 5,
      projectId: 1,
      connectionId: 1,
      status: 'running',
      currentPhase: 'upload',
      backupDir: '/backup',
      errorMessage: '',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '',
    },
    5,
    true
  );
  assert.equal(running.key, 'running');
  assert.equal(running.label, 'Running');

  // Actively rolling back
  const rollingBack = resolveDeploymentStatus(
    {
      id: 6,
      projectId: 1,
      connectionId: 1,
      status: 'failed',
      currentPhase: 'upload',
      backupDir: '/backup',
      errorMessage: 'Failed to write file',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '',
    },
    null,
    false,
    6 // activeRollbackId
  );
  assert.equal(rollingBack.key, 'rolling_back');
  assert.equal(rollingBack.label, 'Rolling back');

  // Rolled back
  const rolledBack = resolveDeploymentStatus(
    {
      id: 7,
      projectId: 1,
      connectionId: 1,
      status: 'rolled_back',
      currentPhase: 'rollback',
      backupDir: '/backup',
      errorMessage: '',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '2026-10-24T10:05:00Z',
    },
    null,
    false
  );
  assert.equal(rolledBack.key, 'rolled_back');
  assert.equal(rolledBack.label, 'Rolled back');

  // Rollback failed
  const rollbackFailed = resolveDeploymentStatus(
    {
      id: 8,
      projectId: 1,
      connectionId: 1,
      status: 'failed',
      currentPhase: 'upload',
      backupDir: '/backup',
      errorMessage: 'Original error',
      rollbackStatus: 'failed',
      rollbackError: 'Backup damaged',
      startedAt: '2026-10-24T10:00:00Z',
      finishedAt: '2026-10-24T10:05:00Z',
    },
    null,
    false
  );
  assert.equal(rollbackFailed.key, 'rollback_failed');
  assert.equal(rollbackFailed.label, 'Rollback failed');
  assert.equal(rollbackFailed.desc, 'Backup damaged');
}

// 2. Formatting tests
{
  assert.equal(
    formatDuration('2026-10-24T10:00:00Z', '2026-10-24T10:00:45Z'),
    '45s'
  );
  assert.equal(
    formatDuration('2026-10-24T10:00:00Z', '2026-10-24T10:02:15Z'),
    '2m 15s'
  );

  assert.equal(formatBytes(0), '0 B');
  assert.equal(formatBytes(512), '512 B');
  assert.equal(formatBytes(1536), '1.5 KB');
  assert.equal(formatBytes(1048576 * 2.5), '2.5 MB');

  assert.equal(
    formatChecksum(
      '3a7bd3e2360a3d29eea436fcfb7e44c735d117c42d1c1835420b6b9942dd4f1b'
    ),
    '3a7bd3e236...dd4f1b'
  );
}

// 3. Stage state tests
{
  // When completed, every stage is completed
  assert.equal(
    resolveStageState('build', 'complete', 'completed'),
    'completed'
  );
  assert.equal(
    resolveStageState('upload', 'complete', 'completed'),
    'completed'
  );

  // When running at 'upload', previous stages completed, current running, later pending
  assert.equal(resolveStageState('build', 'upload', 'running'), 'completed');
  assert.equal(resolveStageState('upload', 'upload', 'running'), 'running');
  assert.equal(resolveStageState('delete', 'upload', 'running'), 'pending');

  // IIS offline skipped if not enabled
  assert.equal(
    resolveStageState('iis_offline', 'complete', 'completed', false),
    'skipped'
  );
}

// 4. Stages that a run never does must not look completed
{
  const run = { status: 'completed', backupDir: '/b', backupMode: 'all' };
  const state = (d, stage) =>
    resolveStageState(stage, 'complete', 'completed', false, skippedStages(d));
  assert.equal(state({ ...run, deleteExtra: false }, 'delete'), 'skipped');
  assert.equal(state({ ...run, deleteExtra: true }, 'delete'), 'completed');
  assert.equal(state({ ...run, deleteExtra: false }, 'backup'), 'completed');
  const none = { ...run, backupMode: 'none', backupDir: '' };
  for (const stage of ['backup', 'verify_backup', 'delete'])
    assert.equal(state(none, stage), 'skipped');
  // Older runs with a backup always deleted extra files.
  assert.equal(state({ ...run, backupMode: '' }, 'delete'), 'completed');
}

// 5. Recovery questions name the server and do not overstate what is known
{
  const run = {
    id: 9,
    connectionHost: 'ftp.acme.test',
    remoteRoot: '/site',
    targetRecorded: true,
    changedServer: true,
    canRollBack: true,
  };
  const text = (q) => [q.title, ...q.lines].join('\n');
  assert.equal(rollbackQuestion(run).action, 'Roll back');
  assert.match(text(rollbackQuestion(run)), /ftp\.acme\.test, folder \/site/);
  assert.doesNotMatch(text(rollbackQuestion(run)), /older version/);
  assert.match(
    text(rollbackQuestion({ ...run, targetRecorded: false })),
    /did not record its server/
  );
  assert.match(
    text(closeRunQuestion(run)),
    /mix of old and new files.*still roll/s
  );
  assert.match(
    text(closeRunQuestion({ ...run, changedServer: false })),
    /changed nothing/
  );
}

// 6. A finished file is not also listed as pending
{
  const entry = (id, relativePath, stage, status) => ({
    id,
    relativePath,
    stage,
    status,
  });
  const shown = latestStates([
    entry(3, 'a.js', 'upload', 'verified'),
    entry(2, 'a.js', 'upload', 'pending'),
    entry(1, 'a.js', 'backup', 'verified'),
    entry(4, 'b.js', 'upload', 'pending'),
  ]);
  assert.deepEqual(shown.map((e) => e.id).sort(), [1, 3, 4]);
}

// Progress names a file that is still on its way, and counts what is done.
{
  const at = (...lines) =>
    deploymentProgress(lines.map((line) => ({ line: `10:00:00 AM  ${line}` })));
  const started = [
    'Backup verified a.js (2/2, 5 bytes)',
    'Uploading 3 file(s) under temporary names',
    'Uploading a.js (5 bytes)',
    'Uploading b.js (2048 bytes)',
  ];
  assert.equal(at('Building', 'main.js | 12 kB'), null);
  assert.deepEqual(at(started[0]), {
    text: 'Copied a.js',
    done: 2,
    total: 2,
    bytes: '',
  });
  assert.deepEqual(at(...started), {
    text: 'Uploading b.js',
    done: 0,
    total: 3,
    bytes: '',
  });
  const one = [...started, 'Upload checked b.js (1/3, 2048/3072 bytes)'];
  assert.deepEqual(at(...one), {
    text: 'Uploading a.js',
    done: 1,
    total: 3,
    bytes: ', 2.0 KB of 3.0 KB',
  });
  const two = at(...one, 'Upload checked a.js (2/3, 2053/3072 bytes)');
  assert.deepEqual([two.text, two.done], ['Uploaded a.js', 2]);
  assert.deepEqual(at(...one, 'Replacing 3 file(s)'), {
    text: '',
    done: 0,
    total: 3,
    bytes: '',
  });
}

console.log('All deployment utility tests passed successfully.');
