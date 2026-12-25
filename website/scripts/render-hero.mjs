#!/usr/bin/env node
// Renders every prompt the homepage terminal shows (see hero-scenes.mjs) into generated/hero.json,
// by running the studio's wasm module under Node. Doing it at build time is what keeps the 19 MB
// module off the homepage.
//
// The primary prompt is the module's own built-in default config, a bundled theme or the built-in
// status line of an agent. The default's transient prompt and
// tooltips are not something the module renders by itself, so they are read from
// `oh-my-posh config export` and rendered as ordinary segments: nothing here restates the theme.
import { execFileSync } from 'node:child_process';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { VICTOR_MONO } from '../font-metrics.mjs';
import { TERMINAL_BACKGROUND } from '../terminal-backgrounds.mjs';
import segmentData from '../segment_data.json' with { type: 'json' };
import { SCENES, THEMES } from './hero-scenes.mjs';
import { splitPrompt } from './split-prompt.mjs';
import { renderSVG } from './wasm-renderer.mjs';

const __filename = fileURLToPath(import.meta.url);
const WEBSITE_DIR = join(dirname(__filename), '..');
const OUTPUT_FILE = join(WEBSITE_DIR, 'generated', 'hero.json');
const THEMES_DIR = join(WEBSITE_DIR, '..', 'themes');
const OMP_BIN = process.env.OMP_BIN || 'oh-my-posh';

const RENDER_OPTIONS = {
  columns: 120,
  backgroundColor: TERMINAL_BACKGROUND.dark,
  fontFamily: VICTOR_MONO.FONT_FAMILY,
  cellWidth: VICTOR_MONO.CELL_WIDTH,
  lineHeight: VICTOR_MONO.LINE_HEIGHT,
  fillAscent: VICTOR_MONO.FILL_ASCENT,
  fillDescent: VICTOR_MONO.FILL_DESCENT,
};

const SECONDS_BETWEEN_PROMPTS = 7;

const GAUGE_BLOCKS = 5;

const TEMPLATE_ERROR = 'unable to create text based on template';

// POSH_CONFIG is how a developer's own shell names their config, and it would win over the default.
function readDefaultConfig() {
  const { POSH_CONFIG: _, ...env } = process.env;

  return JSON.parse(execFileSync(OMP_BIN, ['config', 'export', '--format', 'json'], { encoding: 'utf8', env }));
}

// A segment the data does not mention still renders, as a template error, so the ones a scene leaves
// out have to be recorded as disabled.
function disabledSegments({ blocks }) {
  const types = blocks.flatMap(({ segments }) => segments.map(({ type }) => type));

  return Object.fromEntries(types.map((type) => [type, { enabled: false, data: {} }]));
}

function changes(text = '') {
  return { Changed: text !== '', String: text };
}

function segment(name, overrides = {}) {
  return { enabled: true, data: { ...segmentData.segments[name].data, ...overrides } };
}

function buildData({ folder, git, language, gauge, model, tip, shell = 'pwsh', code = 0 }, time, config) {
  const segments = {
    ...disabledSegments(config),
    text: segment('text'),
    session: segment('session'),
    path: segment('path', { Path: folder, Location: folder }),
    status: segment('status', { Error: code !== 0, String: String(code) }),
    shell: segment('shell', { Name: shell }),
    time: segment('time', { CurrentDate: time }),
  };

  if (git) {
    segments.git = segment('git', {
      RepoName: folder,
      HEAD: '\ue0a0main',
      BranchStatus: git.status,
      Ahead: git.ahead ?? 0,
      Behind: git.behind ?? 0,
      Working: changes(git.working),
      Staging: changes(git.staging),
    });
  }

  if (language) {
    segments[language] = segment(language);
  }

  if (tip) {
    segments[tip] = segment(tip);
  }

  if (gauge) {
    segments.copilot_cli = segment('copilot_cli', {
      Model: { DisplayName: model },
      TokenGauge: '\u25b0'.repeat(gauge) + '\u25b1'.repeat(GAUGE_BLOCKS - gauge),
    });
  }

  return JSON.stringify({
    version: 1,
    env: { ...segmentData.env, Folder: folder, PWD: folder, AbsolutePWD: folder, Shell: shell, Code: code },
    segments,
  });
}

function singleSegmentConfig(palette, promptSegment) {
  return JSON.stringify({
    version: 4,
    palette,
    blocks: [{ type: 'prompt', alignment: 'left', segments: [promptSegment] }],
  });
}

async function render(config, data, format = 'json') {
  const svg = await renderSVG(config, format, data, RENDER_OPTIONS);

  if (svg.includes(TEMPLATE_ERROR)) {
    throw new Error('a segment could not render its template from the scene data');
  }

  return splitPrompt(svg, VICTOR_MONO);
}

function promptTime(index) {
  return new Date(Date.UTC(2026, 2, 17, 9, 41, index * SECONDS_BETWEEN_PROMPTS)).toISOString();
}

async function renderAgentStep({ state, command, picker, output = [] }, index, agent, defaults) {
  return { ...(await render('', buildData(state, promptTime(index), defaults), agent)), command, picker, output };
}

async function renderTransient({ palette, transient_prompt: transientPrompt }, data) {
  if (!transientPrompt) {
    return null;
  }

  const { left } = await render(
    singleSegmentConfig(palette, { type: 'text', style: 'plain', ...transientPrompt }),
    data,
  );

  return left;
}

async function renderStep(step, index, defaults) {
  const { theme } = step.state;
  const themeText = theme ? await readFile(join(THEMES_DIR, `${theme}.omp.json`), 'utf8') : '';
  const config = theme ? JSON.parse(themeText) : defaults;
  const data = buildData({ ...step.state, tip: step.tip }, promptTime(index), config);
  const { left, right } = await render(themeText, data);

  if (!step.command) {
    return { left, right };
  }

  // Without a transient prompt, the shell leaves the full prompt where it was.
  const transient = (await renderTransient(config, data)) ?? left;
  const rendered = { left, right, transient, command: step.command, output: step.output ?? [] };

  if (!step.tip) {
    return rendered;
  }

  const tooltip = defaults.tooltips.find(({ tips }) => tips.includes(step.tip));

  if (!tooltip) {
    throw new Error(`the default config has no tooltip for "${step.tip}"`);
  }

  return { ...rendered, tooltip: (await render(singleSegmentConfig(defaults.palette, tooltip), data)).left };
}

async function renderTheme(name) {
  const text = await readFile(join(THEMES_DIR, `${name}.omp.json`), 'utf8');
  const state = { folder: 'website', git: { status: '\u21911', ahead: 1, working: '~1' } };
  const { left } = await render(text, buildData(state, promptTime(0), JSON.parse(text)));

  return { name, prompt: left };
}

async function main() {
  const defaults = readDefaultConfig();
  const scenes = [];

  for (const { steps, ...scene } of SCENES) {
    const rendered = [];

    for (const [index, step] of steps.entries()) {
      rendered.push(
        scene.agent
          ? await renderAgentStep(step, index, scene.agent, defaults)
          : await renderStep(step, index, defaults),
      );
    }

    scenes.push({ ...scene, steps: rendered });
  }

  const themes = [];

  for (const name of THEMES) {
    themes.push(await renderTheme(name));
  }

  await mkdir(dirname(OUTPUT_FILE), { recursive: true });
  await writeFile(OUTPUT_FILE, JSON.stringify({ scenes, themes }));

  console.log(`Rendered ${scenes.length} homepage scenes and ${themes.length} themes to ${OUTPUT_FILE}`);
}

try {
  await main();
  // The wasm module's main() never returns, so its pending timers can hold the process open.
  process.exit(0);
} catch (error) {
  console.error(`Failed to render the homepage terminal: ${error.message}`);
  process.exit(1);
}
