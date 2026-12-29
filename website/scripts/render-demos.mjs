#!/usr/bin/env node
// Renders the demos of the docs and the blog (see demo-scenes.mjs) into generated/demos, one file
// each, so a page only downloads its own.
import { mkdir, utimes, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

import { buildDemos } from './demo-scenes.mjs';
import { GENERATED_DIR, readDefaultConfig, renderScene, runRender } from './render-scenes.mjs';

const OUTPUT_DIR = join(GENERATED_DIR, 'demos');

await runRender('the demos', async () => {
  const defaults = readDefaultConfig();
  const demos = Object.entries(buildDemos(defaults));

  await mkdir(OUTPUT_DIR, { recursive: true });

  for (const [id, scenes] of demos) {
    const rendered = [];

    for (const scene of scenes) {
      // A lone scene needs no tab to be picked with, which leaves its title bar free for the title
      // the config gives the console.
      rendered.push(await renderScene({ ...scene, titled: scenes.length === 1 }, defaults));
    }

    await writeFile(join(OUTPUT_DIR, `${id}.json`), JSON.stringify(rendered));
  }

  // Overwriting a file leaves its directory's own time alone, which is what ensure-artifacts.mjs reads.
  const now = new Date();
  await utimes(OUTPUT_DIR, now, now);

  console.log(`Rendered ${demos.length} demos to ${OUTPUT_DIR}`);
});
