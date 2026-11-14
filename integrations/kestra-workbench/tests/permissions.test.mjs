import {test} from 'node:test';
import assert from 'node:assert/strict';
import {allowed} from '../src/permissions.ts';
test('read-only and execution capabilities follow the existing Keel permission split',()=>{
 globalThis.window={__keelFlowPermissions:new Set(['flows.read'])};
 assert.equal(allowed('FLOW','VIEW'),true);
 assert.equal(allowed('FLOW','UPDATE'),false);
 assert.equal(allowed('FLOW','EXECUTE'),false);
 assert.equal(allowed('COPILOT','VIEW'),false);
 window.__keelFlowPermissions.add('autojobs.execution.launch');
 assert.equal(allowed('FLOW','EXECUTE'),true);
 assert.equal(allowed('EXECUTION','KILL'),false);
 window.__keelFlowPermissions.add('autojobs.execution.manage');
 assert.equal(allowed('EXECUTION','KILL'),true);
 window.__keelFlowPermissions.add('flows.manage');
 assert.equal(allowed('FLOW','UPDATE'),true);
 assert.equal(allowed('COPILOT','VIEW'),true);
});
