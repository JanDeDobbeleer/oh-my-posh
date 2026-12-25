import assert from 'node:assert/strict';
import test from 'node:test';

import { pickSegments } from './pickSegments.mjs';

const SHOWN = { prompt: '<svg><rect/></svg>', template: '{{ .Full }}' };
const IDS = ['a', 'b', 'c', 'd'];

function pick({ ids = IDS, prompts = {}, count = 2, random = Math.random }) {
  const all = Object.fromEntries(ids.map((id) => [id, prompts[id] ?? SHOWN]));

  return pickSegments(ids.map((id) => ({ id })), all, count, random).map(({ id }) => id);
}

test('a pick holds the requested number of different segments', () => {
  const cases = [
    { name: 'fewer than there are', count: 2, expected: 2 },
    { name: 'more than there are', count: 9, expected: 4 },
  ];

  for (const { name, count, expected } of cases) {
    for (const random of [() => 0, () => 0.5, () => 0.999]) {
      const picked = pick({ count, random });

      assert.equal(picked.length, expected, name);
      assert.equal(new Set(picked).size, expected, name);
    }
  }
});

test('every segment can be picked', () => {
  // The minimal standard generator, so a failure repeats.
  let seed = 1;
  const random = () => {
    seed = (seed * 48271) % 2147483647;

    return seed / 2147483647;
  };
  const picked = new Set(Array.from({ length: 100 }, () => pick({ count: 1, random })[0]));

  assert.deepEqual([...picked].sort(), IDS);
});

test('a segment without a background or a template of its own is left out', () => {
  const prompts = { a: { ...SHOWN, prompt: '<svg><text/></svg>' }, b: { prompt: SHOWN.prompt } };

  assert.deepEqual(pick({ prompts, count: 4 }).sort(), ['c', 'd']);
});

test('every group is shown before one of them is shown twice', () => {
  const segments = [
    ...['a', 'b', 'c', 'd'].map((id) => ({ id, group: 'languages' })),
    { id: 'e', group: 'scm' },
    { id: 'f', group: 'cloud' },
  ];
  const prompts = Object.fromEntries(segments.map(({ id }) => [id, SHOWN]));

  for (const random of [() => 0, () => 0.5, () => 0.999]) {
    const groups = pickSegments(segments, prompts, 3, random).map(({ group }) => group);

    assert.deepEqual(groups.sort(), ['cloud', 'languages', 'scm']);
  }
});
