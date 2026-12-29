import assert from 'node:assert/strict';
import test from 'node:test';

import { extractSamples } from './docs-samples.mjs';

test('every sample config on a page is read as the page renders it', () => {
  const cases = [
    { name: 'no sample', page: 'Just text.', samples: [] },
    { name: 'on one line', page: '<Config data={{ type: "git" }} />', samples: [{ type: 'git' }] },
    { name: 'over several lines', page: '<Config\n  data={{\n    type: "git",\n  }}\n/>', samples: [{ type: 'git' }] },
    { name: 'braces in a template', page: '<Config data={{ template: "{{ .HEAD }}" }} />', samples: [{ template: '{{ .HEAD }}' }] },
    { name: 'an escaped glyph', page: '<Config data={{ template: "\\ue0b0" }} />', samples: [{ template: '\ue0b0' }] },
    { name: 'two samples', page: '<Config data={{ a: 1 }} /> and <Config data={{ b: 2 }} />', samples: [{ a: 1 }, { b: 2 }] },
  ];

  for (const { name, page, samples } of cases) {
    assert.deepEqual(extractSamples(page), samples, name);
  }
});
