// Reads the sample configs of a docs page, so the demo next to a sample renders exactly that sample.
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { findMatchingBrace } from './render-segment-previews.mjs';

const DOCS_DIR = join(dirname(fileURLToPath(import.meta.url)), '..', 'docs');

// The samples are JavaScript, not JSON. MDX already executes them at build time.
export function extractSamples(content) {
  return Array.from(content.matchAll(/<Config\s+data=\{/g), ({ index, 0: opening }) => {
    const start = index + opening.length;
    const literal = content.slice(start, findMatchingBrace(content, start) + 1);

    return new Function(`"use strict"; return (${literal});`)();
  });
}

export function readSample(page, matches) {
  const sample = extractSamples(readFileSync(join(DOCS_DIR, `${page}.mdx`), 'utf8')).find(matches);

  if (!sample) {
    throw new Error(`docs/${page}.mdx no longer has the sample config its demo shows`);
  }

  return sample;
}
