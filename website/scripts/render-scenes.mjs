// Turns a terminal's scenes (see hero-scenes.mjs) into the prompts oh-my-posh really draws for them,
// by running the studio's wasm module under Node. Doing it at build time is what keeps the 19 MB
// module off the pages that show a terminal.
//
// The module only renders a primary prompt. The transient prompt, the tooltips and the other extra
// prompts are read from the same config and rendered as ordinary segments: nothing here restates a
// theme.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { VICTOR_MONO } from '../font-metrics.mjs';
import { TERMINAL_BACKGROUND } from '../terminal-backgrounds.mjs';
import segmentData from '../segment_data.json' with { type: 'json' };
import { promptText, splitRows } from './split-prompt.mjs';
import { renderSVG } from './wasm-renderer.mjs';

const WEBSITE_DIR = join(dirname(fileURLToPath(import.meta.url)), '..');
const THEMES_DIR = join(WEBSITE_DIR, '..', 'themes');
const OMP_BIN = process.env.OMP_BIN || 'oh-my-posh';

export const GENERATED_DIR = join(WEBSITE_DIR, 'generated');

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

const AGENT_SEGMENTS = { antigravity: 'antigravity', claude: 'claude', copilot: 'copilot_cli' };

// What src/prompt/extra.go and config.Segment.RenderPlaceholder fall back to.
const DEFAULT_TEMPLATES = { debug_prompt: '[DBG]: ', secondary_prompt: '> ' };
const DEFAULT_PLACEHOLDER = '...';

// POSH_CONFIG is how a developer's own shell names their config, and it would win over the default.
export function readDefaultConfig() {
  const { POSH_CONFIG: _, ...env } = process.env;

  return JSON.parse(execFileSync(OMP_BIN, ['config', 'export', '--format', 'json'], { encoding: 'utf8', env }));
}

export function readTheme(name) {
  return JSON.parse(readFileSync(join(THEMES_DIR, `${name}.omp.json`), 'utf8'));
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

export function buildData(state, index, config) {
  const { folder, path = folder, git, language, root = false, shell = 'pwsh', code = 0 } = state;
  const time = new Date(Date.UTC(2026, 2, 17, 9, 41, index * SECONDS_BETWEEN_PROMPTS)).toISOString();
  const user = root ? 'root' : (state.user ?? segmentData.env.UserName);
  const segments = {
    ...disabledSegments(config),
    text: segment('text'),
    session: segment('session'),
    path: segment('path', { Path: path, Location: path }),
    status: segment('status', { Error: code !== 0, String: String(code) }),
    shell: segment('shell', { Name: shell }),
    time: segment('time', { CurrentDate: time }),
  };

  if (git) {
    segments.git = segment('git', {
      RepoName: folder,
      HEAD: `\ue0a0${git.branch ?? 'main'}`,
      BranchStatus: git.status,
      Ahead: git.ahead ?? 0,
      Behind: git.behind ?? 0,
      UpstreamGone: git.gone ?? false,
      Working: changes(git.working),
      Staging: changes(git.staging),
    });
  }

  if (language) {
    segments[language] = segment(language);
  }

  if (root) {
    segments.root = segment('root');
  }

  for (const [type, overrides] of Object.entries(state.segments ?? {})) {
    segments[type] = segment(type, overrides);
  }

  return {
    version: 1,
    env: {
      ...segmentData.env,
      Folder: folder,
      PWD: path,
      AbsolutePWD: path,
      Shell: shell,
      Code: code,
      Root: root,
      UserName: user,
    },
    segments,
  };
}

async function renderWindow(config, data, { format = 'json', columns = RENDER_OPTIONS.columns } = {}) {
  const svg = await renderSVG(config, format, JSON.stringify(data), { ...RENDER_OPTIONS, columns });

  if (svg.includes(TEMPLATE_ERROR)) {
    throw new Error('a segment could not render its template from the scene data');
  }

  return svg;
}

export async function renderPrompt(config, data, columns) {
  const { above, left, right } = splitRows(await renderWindow(JSON.stringify(config), data, { columns }), VICTOR_MONO);

  if (!left && !right) {
    throw new Error('the scene data leaves the prompt empty');
  }

  return { above: above.length ? above : undefined, left, right };
}

function withSegments(config, segments) {
  return { ...config, final_space: false, blocks: [{ type: 'prompt', alignment: 'left', segments }] };
}

function extraSegment(config, name) {
  return { type: 'text', style: 'plain', template: DEFAULT_TEMPLATES[name], ...config[name] };
}

async function renderExtra(config, name, data) {
  return (await renderPrompt(withSegments(config, [extraSegment(config, name)]), data)).left;
}

async function renderTitle(config, data) {
  const title = withSegments(config, [{ type: 'text', style: 'plain', template: config.console_title_template }]);

  return promptText(await renderWindow(JSON.stringify(title), data));
}

async function renderTooltip(config, tip, data, right) {
  const tooltips = config.tooltips.filter(({ tips }) => tips.includes(tip));

  if (!tooltips.length) {
    throw new Error(`the config has no tooltip for "${tip}"`);
  }

  const recorded = tooltips
    .filter(({ type }) => !data.segments[type]?.enabled)
    .map(({ type }) => [type, segment(type)]);
  const { left: tooltip } = await renderPrompt(withSegments(config, tooltips), {
    ...data,
    segments: { ...data.segments, ...Object.fromEntries(recorded) },
  });

  switch (config.tooltips_action) {
    case 'extend':
      return right + tooltip;
    case 'prepend':
      return tooltip + right;
    default:
      return tooltip;
  }
}

function mapSegments(config, map) {
  return { ...config, blocks: config.blocks.map((block) => ({ ...block, segments: block.segments.map(map) })) };
}

// Without streaming, a shell shows nothing at all until its slowest segment is done.
async function renderPending(config, slow, data, columns) {
  if (!config.streaming) {
    return {};
  }

  const pending = mapSegments(config, ({ foreground_templates: _, background_templates: __, ...promptSegment }) => {
    if (!slow.includes(promptSegment.type)) {
      return promptSegment;
    }

    return { ...promptSegment, type: 'text', template: promptSegment.placeholder ?? DEFAULT_PLACEHOLDER };
  });

  return renderPrompt(pending, data, columns);
}

// PSReadLine swaps the end of the prompt for one of these two, so the prompt has to end in the first.
function withLineEnd(config, name) {
  const last = config.blocks.length - 1;
  const blocks = config.blocks.map((block, index) => {
    if (index !== last) {
      return block;
    }

    return { ...block, segments: [...block.segments, extraSegment(config, name)] };
  });

  return { ...config, blocks };
}

// The module has no environment to read a variable from, so a state's own become config variables.
function withEnvironment(config, env) {
  if (!env) {
    return config;
  }

  return JSON.parse(JSON.stringify({ ...config, var: { ...config.var, ...env } }).replaceAll('.Env.', '.Var.'));
}

function definedOnly(object) {
  return Object.fromEntries(Object.entries(object).filter(([, value]) => value !== undefined && value !== null));
}

async function renderStep(step, index, { config: sceneConfig, columns, titled }, defaults) {
  const { state, command, output, tip, prompt, slow, unfinished } = step;
  const base = state.theme ? readTheme(state.theme) : definedOnly({ ...defaults, ...sceneConfig });
  const config = withEnvironment(base, state.env);
  const primary = config.valid_line ? withLineEnd(config, 'valid_line') : config;
  const data = buildData(state, index, config);
  const rendered = {
    ...(prompt ? { left: await renderExtra(config, prompt, data) } : await renderPrompt(primary, data, columns)),
    command,
    output,
    unfinished,
  };

  if (titled) {
    rendered.title = await renderTitle(config, data);
  }

  if (slow) {
    rendered.pending = await renderPending(config, slow, data, columns);
  }

  if (!command) {
    return rendered;
  }

  if (config.transient_prompt) {
    rendered.transient = await renderExtra(config, 'transient_prompt', data);
  }

  if (command.includes('\n')) {
    rendered.secondary = await renderExtra(config, 'secondary_prompt', data);
  }

  if (config.error_line) {
    rendered.invalid = await renderPrompt(withLineEnd(config, 'error_line'), data, columns);
  }

  if (tip) {
    rendered.tooltip = await renderTooltip(config, tip, data, rendered.right);
  }

  return rendered;
}

async function renderAgentStep({ state, ...step }, index, agent, defaults) {
  const { gauge, model } = state;
  const data = buildData(state, index, defaults);

  data.segments[AGENT_SEGMENTS[agent]] = segment(AGENT_SEGMENTS[agent], {
    Model: { DisplayName: model },
    TokenGauge: '\u25b0'.repeat(gauge) + '\u25b1'.repeat(GAUGE_BLOCKS - gauge),
  });

  const { left, right } = splitRows(await renderWindow('', data, { format: agent }), VICTOR_MONO);

  return { left, right, ...step };
}

export async function renderScene({ steps, config, columns, titled, ...scene }, defaults) {
  const rendered = [];

  // One at a time: the module keeps its state between renders in globals.
  for (const [index, step] of steps.entries()) {
    rendered.push(
      scene.agent
        ? await renderAgentStep(step, index, scene.agent, defaults)
        : await renderStep(step, index, { config, columns, titled }, defaults),
    );
  }

  return { ...scene, steps: rendered };
}

// The wasm module's main() never returns, so its pending timers would hold the process open.
export async function runRender(name, render) {
  try {
    await render();
    process.exit(0);
  } catch (error) {
    console.error(`Failed to render ${name}: ${error.message}`);
    process.exit(1);
  }
}
