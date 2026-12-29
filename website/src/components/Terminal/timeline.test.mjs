import assert from 'node:assert/strict';
import test from 'node:test';

import { buildTimeline, countLines } from './timeline.mjs';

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

test('the prompt on screen follows the line that is being typed', () => {
  const pipe = 'ls | sort';
  const cases = [
    { name: 'an open pipe', step: { command: pipe, invalid: {} }, shown: 'invalid', at: ['ls |', 'ls | '] },
    { name: 'an open quote', step: { command: 'echo "a"', invalid: {} }, shown: 'invalid', at: ['echo "', 'echo "a'] },
    { name: 'no line error', step: { command: pipe }, shown: 'invalid', at: [] },
    { name: 'a slow prompt without a placeholder', step: { command: 'ls', pending: {} }, shown: 'pending', at: [''] },
    { name: 'a slow prompt with one', step: { command: 'ls', pending: { left: '<svg/>' } }, shown: 'pending', at: ['', 'l', 'ls'] },
  ];

  for (const { name, step, shown, at } of cases) {
    const frames = buildTimeline([step, {}]).filter((frame) => frame.step === 0 && frame.prompt === shown);

    assert.deepEqual(frames.map((frame) => typedText([step], frame)), at, name);
  }
});

test('a slow prompt is complete before its command is entered', () => {
  const step = { command: 'git status', pending: { left: '<svg/>' } };
  const typed = buildTimeline([step]).filter((frame) => typedText([step], frame) === step.command);

  assert.ok(typed.length > 0);
  assert.ok(typed.every((frame) => frame.prompt === 'left'));
});

test('an unfinished command rests on screen and is never entered', () => {
  const frames = buildTimeline([{ command: 'aws s3 ls', unfinished: true }]);
  const last = frames.at(-1);

  assert.equal(last.typed, 'aws s3 ls'.length);
  assert.ok(frames.every((frame) => !frame.entered && frame.duration <= last.duration));
});

test('the terminal is as tall as its longest scene, up to a maximum', () => {
  const above = [{ left: '<svg/>' }];
  const cases = [
    { name: 'output', scenes: [{ steps: [{ command: 'ls', output: ['a', 'b'] }, {}] }], lines: 4 },
    { name: 'the longest scene', scenes: [{ steps: [{}] }, { steps: [{ command: 'ls' }, {}] }], lines: 2 },
    { name: 'a multi-line command', scenes: [{ steps: [{ command: 'if a\nfi' }, {}] }], lines: 3 },
    { name: 'a prompt of two rows', scenes: [{ steps: [{ above, command: 'ls' }, { above }] }], lines: 4 },
    { name: 'two rows that become transient', scenes: [{ steps: [{ above, transient: '<svg/>', command: 'ls' }, { above }] }], lines: 3 },
    { name: 'a stated height', scenes: [{ lines: 6, steps: [{}] }], lines: 6 },
    { name: 'the maximum', scenes: [{ steps: [{ command: 'ls', output: Array(20).fill('a') }] }], lines: 10 },
    { name: 'an agent', scenes: [{ agent: 'claude', steps: [{}] }], lines: 10 },
  ];

  for (const { name, scenes, lines } of cases) {
    assert.equal(countLines(scenes, 10), lines, name);
  }
});
