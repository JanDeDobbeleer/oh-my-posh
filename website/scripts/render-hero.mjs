#!/usr/bin/env node
// Renders every prompt the homepage shows into generated/hero.json: the scenes its terminal plays and
// the themes a visitor can try on (see hero-scenes.mjs).
import { mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

import { GIT, SCENES, THEMES } from './hero-scenes.mjs';
import { buildData, GENERATED_DIR, readDefaultConfig, readTheme, renderPrompt, renderScene, runRender } from './render-scenes.mjs';

const OUTPUT_FILE = join(GENERATED_DIR, 'hero.json');

async function renderTheme(name) {
  const theme = readTheme(name);
  const state = { folder: 'website', git: { ...GIT.ahead, working: '~1' } };
  const { above, left } = await renderPrompt(theme, buildData(state, 0, theme));

  if (above) {
    throw new Error(`${name} draws its prompt on more than one line`);
  }

  return { name, prompt: left };
}

await runRender('the homepage terminal', async () => {
  const defaults = readDefaultConfig();
  const scenes = [];
  const themes = [];

  for (const scene of SCENES) {
    scenes.push(await renderScene(scene, defaults));
  }

  for (const name of THEMES) {
    themes.push(await renderTheme(name));
  }

  await mkdir(GENERATED_DIR, { recursive: true });
  await writeFile(OUTPUT_FILE, JSON.stringify({ scenes, themes }));

  console.log(`Rendered ${scenes.length} homepage scenes and ${themes.length} themes to ${OUTPUT_FILE}`);
});
