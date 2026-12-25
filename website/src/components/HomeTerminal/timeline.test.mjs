import assert from 'node:assert/strict';
import test from 'node:test';

import { buildTimeline } from './timeline.mjs';

function typedText(steps, frame) {
  return steps[frame.step].command?.slice(0, frame.typed) ?? '';
}

test('every command is typed in full, then entered, before the next prompt appears', () => {
  const steps = [{ command: 'cd api' }, { command: 'ls' }, {}];
  const entered = buildTimeline(steps).filter((frame) => frame.entered);

  assert.deepEqual(entered.map((frame) => typedText(steps, frame)), ['cd api', 'ls']);
});

test('a scene ends resting on its last prompt', () => {
  const last = buildTimeline([{ command: 'ls' }, {}]).at(-1);

  assert.equal(last.step, 1);
  assert.ok(!last.entered);
});

test('a step that waits for no command leads to the next one, and only the last one rests', () => {
  const [working, rest] = buildTimeline([{}, {}]);

  assert.equal(working.step, 0);
  assert.equal(rest.step, 1);
  assert.ok(rest.duration > working.duration);
});

test('a tooltip shows from the space after the command name until enter', () => {
  const cases = [
    { name: 'with a tooltip', step: { command: 'aws s3', tooltip: '<svg/>' }, shownFor: ['aws ', 'aws s', 'aws s3'] },
    { name: 'without a tooltip', step: { command: 'aws s3' }, shownFor: [] },
    { name: 'without a space', step: { command: 'aws', tooltip: '<svg/>' }, shownFor: [] },
  ];

  for (const { name, step, shownFor } of cases) {
    const shown = buildTimeline([step]).filter((frame) => frame.showTooltip);

    assert.deepEqual(shown.map((frame) => typedText([step], frame)), shownFor, name);
  }
});
