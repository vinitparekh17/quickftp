import assert from 'node:assert/strict';
import {
  environmentLabel,
  runsInScope,
  securityLabel,
  shortcutName,
} from './selectionScope.ts';

const run = (id, projectId, connectionId) => ({ id, projectId, connectionId });
const runs = [run(1, 1, 1), run(2, 1, 2), run(3, 2, 1)];
const ids = (scope) => runsInScope(runs, scope, 1, 1).map((r) => r.id);
assert.deepEqual(ids('project'), [1, 2]);
assert.deepEqual(ids('connection'), [1, 3]);
assert.deepEqual(ids('pair'), [1]);
assert.deepEqual(ids('all'), [1, 2, 3]);
assert.deepEqual(runsInScope(runs, 'project', null, null), []);

assert.equal(environmentLabel('prod'), 'PRODUCTION');
assert.equal(environmentLabel(''), 'Environment not set');
assert.equal(
  securityLabel({ protocol: 'ftp', tlsVerify: true }),
  'FTP, not encrypted',
  'the certificate setting means nothing without encryption'
);

const press = (key, code, mods = '') =>
  shortcutName({
    key,
    code,
    ctrlKey: mods.includes('c'),
    shiftKey: mods.includes('s'),
    altKey: mods.includes('a'),
    metaKey: false,
  });
assert.equal(press('d', 'KeyD', 'cs'), 'Ctrl+Shift+D');
assert.equal(press('&', 'Digit1', 'c'), 'Ctrl+1', 'other keyboard layouts');
assert.equal(press('F5', 'F5'), 'F5');
assert.equal(press('f', 'KeyF', 'ca'), '', 'AltGr types a character');
console.log('Selection scope and shortcut tests passed');
