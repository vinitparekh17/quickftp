import assert from 'node:assert/strict';
import { backupText, commitText, groupFiles, outcomeOf } from './reviewList.ts';

const file = (path, change, deletable = false) => ({ path, change, deletable });
const files = [
  file('a.js', 'new'),
  file('b.js', 'replaced'),
  file('old.js', 'extra', true),
  file('web.config', 'extra'),
];
const names = (deleteExtra) =>
  Object.entries(groupFiles(files, deleteExtra)).map(
    ([key, list]) => `${key}: ${list.map((item) => item.path)}`
  );
assert.deepEqual(names(true), [
  'deleted: old.js',
  'replaced: b.js',
  'new: a.js',
  'kept: web.config',
]);
assert.deepEqual(names(false), [
  'deleted: ',
  'replaced: b.js',
  'new: a.js',
  'kept: old.js,web.config',
]);
// A file of the build is never shown as deleted, whatever else is set.
assert.equal(outcomeOf(file('b.js', 'replaced', true), true), 'replaced');

const commit = { hash: '8f2c1ab94de07c', branch: 'main', dirty: false };
assert.equal(commitText(commit), '8f2c1ab on main, clean');
assert.equal(
  commitText({ ...commit, branch: '', dirty: true }),
  '8f2c1ab, plus uncommitted changes'
);
const size = (n) => `${n} B`;
const server = [
  { change: 'new', serverSize: 0, protected: '' },
  { change: 'replaced', serverSize: 10, protected: '' },
  { change: 'extra', serverSize: 900, protected: 'excluded' },
];
assert.match(
  backupText(server, 'without_excluded', size),
  /^Backs up 1 file, 10 B\. Not backed up: 1 file, 900 B /
);
assert.match(
  backupText(server, 'all', size),
  /^Backs up all server files \(2 files, 910 B\)/
);
console.log('reviewList tests passed');
