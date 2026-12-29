// The script of every demo in the docs and the blog, in the vocabulary of hero-scenes.mjs. A page
// imports generated/demos/<id>.json and hands it to <Terminal/>.
//
// On top of that vocabulary, a scene has a `config` that overrides parts of the default one, the
// `columns` its prompt is laid out in, and the `lines` it needs when its commands wrap. A step can be
// `unfinished`, to rest on a command that is typed but not entered, name an extra `prompt` it shows
// instead of the primary one, and list the `slow` segments that are not there yet when the prompt
// appears.
//
// The config comes from a sample on the page itself wherever there is one, so a demo cannot drift
// away from the sample next to it.
import { readSample } from './docs-samples.mjs';
import { agentWork, GIT, REQUEST, SCENES } from './hero-scenes.mjs';

const WEBSITE = { folder: 'website', shell: 'zsh', git: GIT.clean };
const POWERSHELL = { ...WEBSITE, shell: 'pwsh' };
const HOME = { folder: '~', shell: 'zsh' };
const INFRA = { folder: 'infra', shell: 'zsh' };
const PROJECTS = '/Users/posh/Projects';

const ADD_A_PAGE = [
  { state: WEBSITE, command: 'touch about.md' },
  { state: { ...WEBSITE, git: GIT.untracked }, command: 'git add about.md' },
  { state: { ...WEBSITE, git: { status: '\u2261', staging: '+1' } }, command: 'git status --short', output: ['A  about.md'] },
  { state: { ...WEBSITE, git: { status: '\u2261', staging: '+1' } } },
];

const EVERY_GIT_STATE = [
  { state: WEBSITE, command: 'touch about.md' },
  { state: { ...WEBSITE, git: GIT.untracked }, command: 'git add . && git commit -qm "docs: about"' },
  { state: { ...WEBSITE, git: GIT.ahead }, command: 'git fetch -q' },
  { state: { ...WEBSITE, git: GIT.diverged } },
];

const FAIL_ONCE = [
  { state: HOME, command: 'foo', output: ['zsh: command not found: foo'] },
  { state: { ...HOME, code: 127 }, command: 'true' },
  { state: HOME },
];

const LEAVE_THE_REPOSITORY = [
  { state: { ...WEBSITE, language: 'node' }, command: 'cd ~' },
  { state: HOME, command: 'cd website' },
  { state: { ...WEBSITE, language: 'node' } },
];

function heroScenes(...ids) {
  return SCENES.filter(({ id }) => ids.includes(id));
}

function agentScene(agent, label, model) {
  const state = { folder: 'api', model };

  return [{
    id: agent,
    label,
    agent,
    steps: [
      { state: { ...state, git: GIT.clean, gauge: 4 }, output: [{ action: label }], command: REQUEST },
      ...agentWork(state),
    ],
  }];
}

function prompt(...segments) {
  return { blocks: [{ type: 'prompt', alignment: 'left', segments }], transient_prompt: null };
}

function still(id, label, config) {
  return { id, label, config, steps: [{ state: WEBSITE }] };
}

function plainText(template, overrides) {
  return { type: 'text', style: 'plain', foreground: 'p:white', template, ...overrides };
}

function shadeRamp(shade) {
  return prompt(...[0, 20, 40, 60].map((percent) => ({
    type: 'text',
    style: 'powerline',
    powerline_symbol: '\ue0b0',
    foreground: '#ffffff',
    background: `${shade}(#3465A4, ${percent})`,
    template: ` ${shade} ${percent} `,
  })));
}

export function buildDemos(defaults) {
  const [{ segments: leftSegments }, { segments: rightSegments }] = defaults.blocks;
  const pick = (...types) => leftSegments.filter(({ type }) => types.includes(type));
  const folderPrompt = prompt(...pick('path', 'status'));
  const statusLess = pick('path', 'git');

  const fullPrompt = { transient_prompt: null };
  const rightPrompt = { type: 'rprompt', segments: rightSegments };
  const rightBlock = { type: 'prompt', alignment: 'right', segments: rightSegments };
  const leftBlock = { type: 'prompt', alignment: 'left', segments: pick('path', 'git', 'status') };
  const inputLine = {
    type: 'prompt',
    alignment: 'left',
    newline: true,
    segments: [plainText('\u276f', { foreground: 'p:green' })],
  };
  const twoLines = (right) => ({ blocks: [leftBlock, { ...rightBlock, ...right }, inputLine], transient_prompt: null });

  const block = 'configuration/block';
  const colors = 'configuration/colors';
  const segmentPage = 'configuration/segment';
  const templates = 'configuration/templates';
  const tooltips = 'configuration/tooltips';

  const filler = readSample(block, ({ blocks: [{ filler: text }] }) => text === '.').blocks[0];
  const overflowFiller = readSample(block, ({ blocks: [{ overflow }] }) => overflow).blocks[0];
  const restartCycle = readSample(block, ({ blocks }) => blocks.some(({ restart_cycle: restart }) => restart));
  const { cycle } = readSample(colors, (sample) => sample.cycle);
  const { palettes } = readSample(colors, (sample) => sample.palettes);
  const paletteSample = readSample(colors, ({ palette }) => palette?.git);
  const gitTooltip = readSample(tooltips, (sample) => sample.tooltips?.[0]?.type === 'git');
  const cloudTooltips = readSample(tooltips, (sample) => sample.tooltips?.length === 2);

  const accordion = {
    id: 'accordion',
    label: 'Accordion',
    config: prompt(
      ...pick('path'),
      { ...pick('git')[0], style: 'accordion' },
      {
        type: 'node',
        style: 'accordion',
        powerline_symbol: '\ue0b0',
        foreground: 'p:white',
        background: 'p:blue',
        template: ' \ue718 {{ .Full }} ',
      },
    ),
    steps: LEAVE_THE_REPOSITORY,
  };

  const longPath = {
    ...WEBSITE,
    folder: 'languages',
    path: '~/dev/website/docs/segments/languages',
    git: { ...GIT.clean, branch: 'docs/language-pages' },
  };
  const overflowScene = (overflow, label, right) => ({
    id: overflow,
    label,
    columns: 80,
    config: {
      ...twoLines({ ...right, overflow }),
      blocks: twoLines({ ...right, overflow }).blocks.map((promptBlock, index) => {
        if (index !== 0) {
          return promptBlock;
        }

        return { ...promptBlock, segments: promptBlock.segments.map((segment) => ({ ...segment, options: { ...segment.options, style: 'full' } })) };
      }),
    },
    steps: [
      { state: { ...WEBSITE, path: '~/dev/website' }, command: 'cd docs/segments/languages' },
      { state: longPath },
    ],
  });

  const tooltipAction = (action) => ({
    id: action,
    label: action,
    keepRight: true,
    config: { ...folderPrompt, blocks: [...folderPrompt.blocks, rightPrompt], tooltips_action: action },
    steps: [{ state: INFRA, tip: 'aws', command: 'aws s3 ls', unfinished: true }],
  });

  const typeALoop = [
    {
      state: WEBSITE,
      command: 'for page in *.md; do\necho $page\ndone',
      output: ['README.md', 'about.md'],
    },
    { state: WEBSITE },
  ];

  const sampleConfig = readSample('configuration/sample', () => true);

  return {
    accordion: [accordion],

    antigravity: agentScene('antigravity', 'Antigravity CLI', 'Gemini 3 Pro'),

    block: [
      { id: 'left', label: 'Left', config: { ...fullPrompt, blocks: [leftBlock] }, steps: ADD_A_PAGE },
      { id: 'right', label: 'Left and right', config: twoLines(), steps: ADD_A_PAGE },
      { id: 'rprompt', label: 'Right prompt', keepRight: true, config: { ...fullPrompt, blocks: [leftBlock, rightPrompt] }, steps: ADD_A_PAGE },
    ],

    'block-filler': [{ id: 'filler', label: 'Filler', config: twoLines(filler), steps: ADD_A_PAGE }],

    'block-overflow': [
      overflowScene('break', 'break', { filler: overflowFiller.filler }),
      overflowScene('hide', 'hide', overflowFiller),
    ],

    'block-restart-cycle': [
      { id: 'continue', label: 'restart_cycle: false', restart: false },
      { id: 'restart', label: 'restart_cycle: true', restart: true },
    ].map(({ id, label, restart }) => still(id, label, {
      ...fullPrompt,
      cycle,
      blocks: restartCycle.blocks.map((sampleBlock, index) => ({
        ...sampleBlock,
        restart_cycle: sampleBlock.restart_cycle && restart,
        segments: index === 0 ? pick('path', 'git') : pick('session'),
      })),
    })),

    claude: agentScene('claude', 'Claude Code', 'Opus 4.5'),

    'color-overrides': [still('overrides', 'Color overrides', prompt(...[
      ['foreground ', '<#CB4B16>\u250f[</>'],
      ['  both ', '<#CB4B16,#FFFFFF>\u250f[</>'],
      ['  background ', '<,#FFFFFF>\u250f[</>'],
    ].flatMap(([label, template]) => [
      plainText(label),
      { ...plainText(), foreground: 'p:blue', ...readSample(colors, (sample) => sample.template === template) },
    ])))],

    'color-templates': [{
      id: 'templates',
      label: 'Color templates',
      config: prompt({
        ...readSample(colors, ({ type, foreground_templates: list }) => type === 'aws' && list),
        // The sample leaves the template to the segment, which the wasm module does not carry.
        template: ' \ue7ad {{ .Profile }} ',
      }),
      steps: ['production', 'default', 'jan'].map((profile, index, profiles) => ({
        state: { ...INFRA, segments: { aws: { Profile: profile } } },
        command: profiles[index + 1] && `export AWS_PROFILE=${profiles[index + 1]}`,
      })),
    }],

    copilot: heroScenes('agents').map((scene) => ({ ...scene, label: 'GitHub Copilot CLI' })),

    // Two of its commands do not fit on one line.
    customize: heroScenes('themes').map((scene) => ({ ...scene, lines: 6 })),

    cycle: [{
      id: 'cycle',
      label: 'Cycle',
      config: { ...prompt(...pick('session', 'path', 'git')), cycle },
      steps: LEAVE_THE_REPOSITORY,
    }],

    'debug-prompt': [{
      id: 'debug',
      label: 'Debug prompt',
      config: { ...folderPrompt, ...readSample('configuration/debug-prompt', (sample) => sample.debug_prompt) },
      steps: [
        {
          state: POWERSHELL,
          command: './deploy.ps1',
          output: [
            "Hit Line breakpoint on '/home/alice/website/deploy.ps1:3'",
            '',
            'At /home/alice/website/deploy.ps1:3 char:1',
            '+ Copy-Item -Recurse $source $target',
            '+ ~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~',
          ],
        },
        { state: POWERSHELL, prompt: 'debug_prompt', command: '$target', output: ['/var/www/website'] },
        { state: POWERSHELL, prompt: 'debug_prompt', command: 'continue' },
        { state: POWERSHELL },
      ],
    }],

    gradients: [
      still('linear', 'linear-gradient', prompt({
        ...plainText('Every character moves on to the next color'),
        ...readSample(colors, ({ foreground }) => foreground?.startsWith('linear-gradient')),
      })),
      still('dark', 'dark-gradient', prompt({
        ...plainText(' From this blue to a darker one '),
        ...readSample(colors, ({ background }) => background?.startsWith('dark-gradient')),
      })),
      still('connected', 'Next to a segment', prompt(
        { ...pick('path')[0], background: 'linear-gradient(p:orange, p:yellow)' },
        ...pick('git'),
      )),
    ],

    introduction: heroScenes('git', 'languages'),

    'line-error': [{
      id: 'line-error',
      label: 'Line error',
      config: {
        ...prompt(plainText('{{ .Folder }} ', { foreground: 'p:yellow' })),
        ...readSample('configuration/line-error', (sample) => sample.valid_line),
      },
      steps: [
        { state: POWERSHELL, command: 'Get-ChildItem -Name | Sort-Object', output: ['about.md', 'README.md'] },
        { state: POWERSHELL, command: 'Write-Output "Hello', unfinished: true },
      ],
    }],

    maps: [{
      id: 'maps',
      label: 'Maps',
      config: { ...prompt(...pick('session', 'path')), ...readSample('configuration/general', (sample) => sample.maps) },
      steps: [
        { state: { ...HOME, user: 'jan' }, command: 'sudo zsh' },
        { state: { ...HOME, root: true } },
      ],
    }],

    palette: [{
      id: 'palette',
      label: 'Palette',
      config: {
        ...prompt({ ...pick('git')[0], ...readSample(colors, ({ type, background }) => type === 'git' && background === 'p:git') }),
        ...paletteSample,
      },
      steps: EVERY_GIT_STATE,
    }],

    palettes: [{
      id: 'palettes',
      label: 'Palettes',
      config: { ...prompt(...pick('session', 'path', 'git', 'status')), palette: null, palettes },
      steps: [
        { state: { ...WEBSITE, git: GIT.modified }, command: 'pwsh' },
        { state: { ...POWERSHELL, git: GIT.modified }, command: 'exit' },
        { state: { ...WEBSITE, git: GIT.modified } },
      ],
    }],

    sample: [{ id: 'sample', label: 'Sample', config: { ...sampleConfig, transient_prompt: null }, steps: ADD_A_PAGE }],

    'secondary-prompt': [
      { id: 'default', label: 'Default', config: { ...folderPrompt, secondary_prompt: null }, steps: typeALoop },
      {
        id: 'custom',
        label: 'Custom',
        config: { ...folderPrompt, ...readSample('configuration/secondary-prompt', (sample) => sample.secondary_prompt) },
        steps: typeALoop,
      },
    ],

    'segment-folders': [{
      id: 'folders',
      label: 'Folders',
      config: prompt(
        { ...pick('path')[0], template: ' \uea83 {{ .Folder }} ' },
        {
          ...pick('git')[0],
          ...readSample(segmentPage, ({ include_folders: include, exclude_folders: exclude }) => include && exclude),
        },
      ),
      steps: [
        { state: { ...WEBSITE, folder: 'Foo', path: `${PROJECTS}/Foo` }, command: 'cd ../secret-project' },
        { state: { ...WEBSITE, folder: 'secret-project', path: `${PROJECTS}/secret-project` }, command: 'cd ~/dotfiles' },
        { state: { ...WEBSITE, folder: 'dotfiles', path: '/Users/posh/dotfiles' }, command: 'cd -' },
        { state: { ...WEBSITE, folder: 'secret-project', path: `${PROJECTS}/secret-project` } },
      ],
    }],

    'segment-hide': [
      {
        id: 'conditionally',
        label: 'Conditionally',
        config: prompt(...pick('path'), readSample(segmentPage, ({ template }) => template?.includes('.Env.POSH_ENV'))),
        steps: [
          { state: { folder: 'website', shell: 'zsh' }, command: 'export POSH_ENV=staging' },
          { state: { folder: 'website', shell: 'zsh', env: { POSH_ENV: 'staging' } }, command: 'unset POSH_ENV' },
          { state: { folder: 'website', shell: 'zsh' } },
        ],
      },
      {
        id: 'toggle',
        label: 'On the fly',
        config: fullPrompt,
        steps: [
          { state: WEBSITE, command: 'oh-my-posh toggle git' },
          { state: { ...WEBSITE, git: undefined }, command: 'oh-my-posh toggle git' },
          { state: WEBSITE },
        ],
      },
    ],

    'segment-styles': [
      { id: 'powerline', label: 'Powerline', config: prompt(...statusLess), steps: LEAVE_THE_REPOSITORY },
      {
        id: 'plain',
        label: 'Plain',
        config: prompt(...statusLess.map(({ background, background_templates: _, foreground_templates: __, ...segment }) => ({
          ...segment,
          style: 'plain',
          foreground: background,
        }))),
        steps: LEAVE_THE_REPOSITORY,
      },
      {
        id: 'diamond',
        label: 'Diamond',
        config: prompt(...statusLess.map((segment) => ({
          ...segment,
          style: 'diamond',
          leading_diamond: '\ue0b6',
          trailing_diamond: '\ue0b4',
        }))),
        steps: LEAVE_THE_REPOSITORY,
      },
      accordion,
    ],

    shades: [
      still('darken', 'darken', shadeRamp('darken')),
      still('lighten', 'lighten', shadeRamp('lighten')),
    ],

    shell: heroScenes('shells'),

    streaming: [
      { id: 'without', label: 'Without streaming', config: fullPrompt },
      {
        id: 'with',
        label: 'With streaming',
        config: { ...fullPrompt, ...readSample('configuration/streaming', (sample) => sample.streaming) },
      },
    ].map((scene) => ({ ...scene, steps: ADD_A_PAGE.map((step) => ({ ...step, slow: ['git'] })) })),

    'template-decoration': [still('decoration', 'Text decoration', prompt(plainText(
      '<b>bold</b> <u>underline</u> <o>overline</o> <i>italic</i> <s>strikethrough</s> <d>dimmed</d> <r>reversed</r>',
    )))],

    'template-segments': [{
      id: 'segments',
      label: 'Cross segment properties',
      config: prompt(...pick('path', 'git'), {
        ...pick('status')[0],
        ...readSample(templates, ({ template }) => template?.includes('.Segments.Git.UpstreamGone')),
      }),
      steps: [
        { state: { ...WEBSITE, git: { ...GIT.clean, branch: 'about' } }, command: 'foo', output: ['zsh: command not found: foo'] },
        { state: { ...WEBSITE, git: { ...GIT.clean, branch: 'about' }, code: 127 }, command: 'git fetch --prune', output: [' - [deleted]         (none)     -> origin/about'] },
        { state: { ...WEBSITE, git: { status: '\u2262', branch: 'about', gone: true } } },
      ],
    }],

    'template-variables': [
      still('variables', 'Config variables', { transient_prompt: null, ...readSample(templates, (sample) => sample.var) }),
    ],

    title: [{
      id: 'title',
      label: 'Console title',
      config: { ...folderPrompt, ...readSample('configuration/title', (sample) => sample.console_title_template) },
      steps: [
        { state: { folder: 'omp', shell: 'zsh' }, command: 'cd ../website' },
        { state: { folder: 'website', shell: 'zsh' }, command: 'sudo zsh' },
        { state: { folder: 'website', shell: 'zsh', root: true }, command: 'exit' },
        { state: { folder: 'website', shell: 'zsh' } },
      ],
    }],

    'tooltip-action': ['replace', 'extend', 'prepend'].map(tooltipAction),

    tooltips: [
      {
        id: 'git',
        label: 'One tooltip',
        config: { ...folderPrompt, tooltips: gitTooltip.tooltips },
        steps: [
          { state: { ...WEBSITE, git: GIT.modified }, tip: 'git', command: 'git add .' },
          { state: { ...WEBSITE, git: GIT.staged }, tip: 'g', command: 'g commit', unfinished: true },
        ],
      },
      {
        id: 'cloud',
        label: 'Several tooltips',
        config: { ...prompt(...pick('path')), tooltips: cloudTooltips.tooltips },
        steps: [
          { state: INFRA, tip: 'aws', command: 'aws configure list-profiles', output: ['anycompany-prod'] },
          { state: INFRA, tip: 'terraform', command: 'terraform apply', unfinished: true },
        ],
      },
    ],

    transient: [
      { id: 'full', label: 'Without', config: fullPrompt, steps: ADD_A_PAGE },
      {
        id: 'transient',
        label: 'With a transient prompt',
        config: readSample('configuration/transient', ({ transient_prompt: sample }) => sample?.background),
        steps: ADD_A_PAGE,
      },
    ],

    'transient-color': [{
      id: 'color',
      label: 'Transient prompt',
      config: {
        transient_prompt: {
          background: 'p:yellow',
          background_templates: ['{{ if gt .Code 0 }}p:red{{ end }}'],
          foreground: 'p:black',
          foreground_templates: ['{{ if gt .Code 0 }}p:white{{ end }}'],
          template: '<background,transparent>\ue0b6</> {{ .Folder }} <background,transparent>\ue0b0</><,transparent> </>',
        },
      },
      steps: FAIL_ONCE,
    }],

    upgrade: [{
      id: 'upgrade',
      label: 'Upgrade notice',
      steps: [
        {
          state: HOME,
          command: 'zsh',
          output: [
            '',
            'A new release of Oh My Posh is available: v29.0.0 \u2192 v29.1.0',
            "To upgrade, run: 'oh-my-posh upgrade'",
            '',
            "To enable automated upgrades, run: 'oh-my-posh enable upgrade'.",
          ],
        },
        { state: HOME },
      ],
    }],
  };
}
