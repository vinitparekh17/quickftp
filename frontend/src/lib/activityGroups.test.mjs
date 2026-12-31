import assert from 'node:assert/strict';
import { orderTransfers, pageItems } from './activityGroups.ts';

const item = (id, status, finishedAt) => ({ id, status, finishedAt });
// As the backend keeps it: the file that was added last comes first.
const rows = orderTransfers([
  item('8 added last', 'Queued'),
  item('7', 'Queued'),
  item('6', 'Running'),
  item('5', 'Waiting'),
  item('4', 'Running'),
  item('3', 'Failed', '2026-12-31T10:00:09Z'),
  item('2', 'Completed', '2026-12-31T10:00:01.5Z'),
  item('1', 'Completed', '2026-12-31T10:00:01.25Z'),
  item('0 took long', 'Skipped', '2026-12-31T10:00:08Z'),
]);
assert.deepEqual(
  rows.map((row) => row.item.id),
  ['4', '6', '5', '7', '8 added last', '3', '0 took long', '2', '1']
);
assert.deepEqual(
  [...new Set(rows.map((row) => row.section))],
  [
    'Transferring now',
    'Needs your answer',
    'Next, in this order',
    'Not transferred',
    'Finished',
  ]
);

const many = orderTransfers(
  Array.from({ length: 3252 }, (_, i) => item(String(i), 'Interrupted'))
);
assert.equal(many.length, 3252);
assert.equal(pageItems(many, 0).length, 50);
assert.equal(pageItems(many, 65).length, 2);
console.log('Transfer order tests passed: running first, then the queue');
