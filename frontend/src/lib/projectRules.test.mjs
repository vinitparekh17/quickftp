import assert from 'node:assert/strict';
import {
  DEFAULT_KEEP,
  publishCommand,
  publishRuntime,
  readRules,
  RUNTIMES,
} from './projectRules.ts';

for (const { id } of RUNTIMES)
  assert.equal(publishRuntime(publishCommand(id)), id);
assert.equal(publishRuntime('  dotnet  publish -c Release '), '');
assert.equal(publishRuntime('dotnet publish -c Release -o out'), null);
assert.equal(publishRuntime(''), null);

// A project from before the keep list is protected; an emptied list stays empty.
assert.deepEqual(readRules('{"exclude":["a"]}').keep, DEFAULT_KEEP);
assert.deepEqual(readRules('{"exclude":["a"]}').exclude, ['a']);
assert.deepEqual(readRules('{"keep":[]}').keep, []);
assert.deepEqual(readRules('null').keep, DEFAULT_KEEP);
assert.deepEqual(readRules('broken').keep, DEFAULT_KEEP);
console.log('projectRules tests passed');
