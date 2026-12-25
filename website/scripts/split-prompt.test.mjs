import assert from 'node:assert/strict';
import test from 'node:test';

import { splitPrompt } from './split-prompt.mjs';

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
