import assert from 'node:assert/strict';
import test from 'node:test';

import { promptText, splitPrompt, splitRows } from './split-prompt.mjs';

const METRICS = { FONT_FAMILY: 'Mono', LINE_HEIGHT: 2 };
const CHROME = '<rect class="omp-window" x="0" y="0" width="400" height="90"/>' +
  '<text class="omp-window-control" x="380" y="10">×</text>';

function text(content, x, y = 50) {
  return `<text xml:space="preserve" x="${x}" y="${y}" textLength="${content.length * 10}">${content}</text>`;
}

function labels(svg) {
  return svg && Array.from(svg.matchAll(/<text[^>]*>([^<]*)</g), ([, label]) => label);
}

test('a prompt splits around the cursor without the window or watermark', () => {
  const cases = [
    { name: 'both prompts', row: text('left', 10) + text('_', 50) + text('   ', 60) + text('right', 90), left: ['left'], right: ['right'] },
    { name: 'a right-aligned block', row: text('left', 10) + text(' '.repeat(12), 50) + text('right', 170) + text('_', 220), left: ['left'], right: ['right'] },
    { name: 'no right prompt', row: text('left', 10) + text('_', 50), left: ['left'], right: null },
  ];

  for (const { name, row, left, right } of cases) {
    const result = splitPrompt(`<svg>${CHROME}${row}${text('ohmyposh.dev', 10, 114)}</svg>`, METRICS);

    assert.deepEqual(labels(result.left), left, name);
    assert.deepEqual(labels(result.right), right, name);
  }
});

test('the left prompt keeps the space before the cursor', () => {
  const { left } = splitPrompt(text('left', 10) + text(' ', 50) + text('_', 60), METRICS);

  assert.match(left, /viewBox="10 26 50 32"/);
});

test('a prompt scales with the text around it', () => {
  const [root] = splitPrompt(text('left', 10) + text('_', 50), METRICS).left.match(/<svg[^>]*>/);

  assert.match(root, /width="2.5em"/);
  assert.doesNotMatch(root, /font-size/);
});

test('a prompt that cannot be placed on one line is rejected', () => {
  const cases = [
    { name: 'no cursor', svg: text('left', 10), error: /no cursor/ },
    { name: 'two rows', svg: text('first', 10, 18) + text('second', 10) + text('_', 70), error: /more than one row/ },
  ];

  for (const { name, svg, error } of cases) {
    assert.throws(() => splitPrompt(svg, METRICS), error, name);
  }
});

test('the rows above the cursor split into a left block, a filler and a right block', () => {
  const dots = Array.from({ length: 12 }, (_, index) => text('.', 50 + index * 10, 18)).join('');
  const cases = [
    { name: 'one block', row: text('left', 10, 18), left: ['left'], fill: null, right: null },
    { name: 'two blocks', row: text('left', 10, 18) + text(' '.repeat(12), 50, 18) + text('right', 170, 18), left: ['left'], fill: null, right: ['right'] },
    { name: 'a filler', row: text('left', 10, 18) + dots + text('right', 170, 18), left: ['left'], fill: Array(12).fill('.'), right: ['right'] },
  ];

  for (const { name, row, left, fill, right } of cases) {
    const result = splitRows(`<svg>${CHROME}${row}${text('input', 10)}${text('_', 60)}</svg>`, METRICS);

    assert.deepEqual(result.above.map((part) => [part.left, part.fill, part.right].map(labels)), [[left, fill, right]], name);
    assert.deepEqual(labels(result.left), ['input'], name);
  }
});

test('the text of a prompt leaves out the window, the cursor and the watermark', () => {
  const svg = `<svg>${CHROME}${text('zsh in ', 10)}${text('website', 80)}${text('_', 150)}${text('ohmyposh.dev', 10, 114)}</svg>`;

  assert.equal(promptText(svg), 'zsh in website');
});
