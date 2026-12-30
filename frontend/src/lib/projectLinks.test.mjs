import assert from 'node:assert/strict';
import { connectionFor, linkedConnections } from './projectLinks.ts';

const connections = [
  { id: 1, environment: 'prod' },
  { id: 2, environment: 'dev' },
  { id: 3, environment: '' },
  { id: 4, environment: 'test' },
];
const project = { id: 7, connectionIds: [1, 2, 3] };
const runs = [
  { id: 5, projectId: 7, connectionId: 3 },
  { id: 6, projectId: 7, connectionId: 1 },
  { id: 9, projectId: 8, connectionId: 2 },
];

assert.deepEqual(
  linkedConnections(project, connections).map((c) => c.id),
  [2, 1, 3]
);
assert.deepEqual(linkedConnections(null, connections), []);

assert.equal(connectionFor(project, connections, 2, runs), 2, 'last chosen');
assert.equal(
  connectionFor(project, connections, 4, runs),
  1,
  'a connection of another project is never used, the newest run decides'
);
assert.equal(
  connectionFor(project, connections, undefined, []),
  2,
  'never deployed: development comes before production'
);
assert.equal(
  connectionFor({ id: 7, connectionIds: [2] }, connections, 1, runs),
  2,
  'a removed link is not used again'
);
assert.equal(
  connectionFor({ id: 7, connectionIds: [] }, connections, 1, runs),
  null
);

console.log('projectLinks tests passed');
