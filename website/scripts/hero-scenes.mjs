// The homepage terminal's script: what is typed, what it prints and the machine state each prompt
// renders from. scripts/render-scenes.mjs turns every state into the prompt oh-my-posh really draws.
//
// Each step is one prompt plus the command typed at it, so a command's effect (a dirty tree, an
// exit code) belongs to the state of the step after it. A step without a command rests on its
// prompt. `tip` renders the default config's tooltip for that command. `theme` is a bundled theme.
//
// A scene with an `agent` plays a coding agent instead of a shell. Its prompts are the status line,
// `gauge` is how many of the five context blocks are left, a step's output is what the agent did to
// reach that state, and a command is a request typed to the agent. A `picker` is a menu that is only
// on screen during its own step.
export const GIT = {
  clean: { status: '\u2261' },
  untracked: { status: '\u2261', working: '?1' },
  modified: { status: '\u2261', working: '~1' },
  modifiedTwice: { status: '\u2261', working: '~2' },
  untrackedAndModified: { status: '\u2261', working: '?1 ~1' },
  staged: { status: '\u2261', staging: '+1 ~1' },
  ahead: { status: '\u21911', ahead: 1 },
  diverged: { status: '\u21911 \u21931', ahead: 1, behind: 1 },
};

const THEMED = { folder: 'website', shell: 'zsh', git: GIT.modified };
const MODELS = ['Sonnet 4.5', 'Opus 4.5', 'Haiku 4.5'];
const [FIRST_MODEL, NEXT_MODEL] = MODELS;
export const REQUEST = 'Limit how often a user can try to log in';
const AGENT = { folder: 'api', model: NEXT_MODEL };

function switchTheme(name) {
  return `eval "$(oh-my-posh init zsh --config ${name})"`;
}

function pickModel(selected) {
  return { title: 'Select a new model', options: MODELS, selected };
}

// What every agent does with REQUEST, so the scenes that play one only differ in who does the work.
export function agentWork(agent) {
  return [
    { state: { ...agent, git: GIT.clean, gauge: 4 }, output: [{ action: 'Read', target: 'auth/login.go', detail: '84 lines read' }] },
    { state: { ...agent, git: GIT.clean, gauge: 3 }, output: [{ action: 'Read', target: 'auth/login_test.go', detail: '112 lines read' }] },
    { state: { ...agent, git: GIT.modified, gauge: 3 }, output: [{ action: 'Edit', target: 'auth/login.go', detail: '+18 -2' }] },
    { state: { ...agent, git: GIT.modifiedTwice, gauge: 2 }, output: [{ action: 'Edit', target: 'auth/login_test.go', detail: '+31' }] },
    { state: { ...agent, git: GIT.modifiedTwice, gauge: 2 }, output: [{ action: 'Run', target: 'go test ./...', detail: 'passed' }] },
    { state: { ...agent, git: GIT.modifiedTwice, gauge: 2 }, output: [{ target: 'A user can now try five times a minute. The tests pass.' }], command: 'Commit it' },
    { state: { ...agent, git: GIT.ahead, gauge: 1 }, output: [{ action: 'Run', target: 'git commit -am "feat: limit login attempts"' }] },
    { state: { ...agent, git: GIT.ahead, gauge: 1 }, output: [{ target: 'Committed to main.' }] },
  ];
}

// The themes the homepage lets a visitor try on. Each has to draw its prompt on a single line.
export const THEMES = [
  'catppuccin', 'M365Princess', 'dracula', 'cobalt2', 'agnoster', 'marcduiker',
  'powerline', 'half-life', 'tonybaloney', 'hotstick.minimal', 'robbyrussell', 'zash',
];

export const SCENES = [
  {
    id: 'git',
    label: 'Git',
    steps: [
      { state: { folder: 'website', shell: 'zsh', git: GIT.clean }, command: 'touch about.md' },
      { state: { folder: 'website', shell: 'zsh', git: GIT.untracked }, command: 'echo "See about.md" >> README.md' },
      { state: { folder: 'website', shell: 'zsh', git: GIT.untrackedAndModified }, command: 'git diff --stat', output: [' README.md | 1 +', ' 1 file changed, 1 insertion(+)'] },
      { state: { folder: 'website', shell: 'zsh', git: GIT.untrackedAndModified }, command: 'git add .' },
      { state: { folder: 'website', shell: 'zsh', git: GIT.staged }, command: 'git commit -m "docs: add about page"', output: ['[main 1a2b3c4] docs: add about page', ' 2 files changed, 1 insertion(+)', ' create mode 100644 about.md'] },
      { state: { folder: 'website', shell: 'zsh', git: GIT.ahead }, command: 'git fetch', output: ['From https://github.com/alice/website', '   9f8e7d6..5c6b7a8  main       -> origin/main'] },
      { state: { folder: 'website', shell: 'zsh', git: GIT.diverged }, command: 'git pull --rebase', output: ['Successfully rebased and updated refs/heads/main.'] },
      { state: { folder: 'website', shell: 'zsh', git: GIT.ahead }, command: 'git push', output: ['To https://github.com/alice/website.git', '   5c6b7a8..7d8e9f0  main -> main'] },
      { state: { folder: 'website', shell: 'zsh', git: GIT.clean } },
    ],
  },
  {
    id: 'languages',
    label: 'Languages',
    steps: [
      { state: { folder: 'dev' }, command: 'cd api' },
      { state: { folder: 'api', git: GIT.modified, language: 'go' }, command: 'go test ./...', output: ['--- FAIL: TestLogin (0.00s)', 'FAIL    example.com/api/auth    0.012s'] },
      { state: { folder: 'api', git: GIT.modified, language: 'go', code: 1 }, command: 'code auth/login.go' },
      { state: { folder: 'api', git: GIT.modified, language: 'go' }, command: 'go test ./...', output: ['ok      example.com/api/auth    0.011s'] },
      { state: { folder: 'api', git: GIT.modified, language: 'go' }, command: 'cd ../web' },
      { state: { folder: 'web', git: GIT.clean, language: 'node' }, command: 'cd ../models' },
      { state: { folder: 'models', git: GIT.clean, language: 'python' } },
    ],
  },
  {
    id: 'tooltips',
    label: 'Tooltips',
    steps: [
      { state: { folder: 'infra', git: GIT.clean }, tip: 'aws', command: 'aws s3 ls', output: ['2026-03-02 10:12:44 contoso-assets', '2026-03-09 16:31:08 contoso-backups'] },
      { state: { folder: 'infra', git: GIT.clean }, tip: 'az', command: 'az group list --output table', output: ['Name         Location    Status', 'contoso-web  westeurope  Succeeded'] },
      { state: { folder: 'infra', git: GIT.clean } },
    ],
  },
  {
    id: 'shells',
    label: 'Shells',
    steps: [
      { state: { folder: 'website', git: GIT.clean, shell: 'pwsh' }, command: 'zsh' },
      { state: { folder: 'website', git: GIT.clean, shell: 'zsh' }, command: 'fish' },
      { state: { folder: 'website', git: GIT.clean, shell: 'fish' }, command: 'nu' },
      { state: { folder: 'website', git: GIT.clean, shell: 'nu' } },
    ],
  },
  {
    id: 'themes',
    label: 'Themes',
    steps: [
      { state: { ...THEMED }, command: switchTheme('jandedobbeleer') },
      { state: { ...THEMED, theme: 'jandedobbeleer' }, command: switchTheme('dracula') },
      { state: { ...THEMED, theme: 'dracula' }, command: switchTheme('robbyrussell') },
      { state: { ...THEMED, theme: 'robbyrussell' } },
    ],
  },
  {
    id: 'agents',
    label: 'AI agents',
    agent: 'copilot',
    steps: [
      { state: { ...AGENT, model: FIRST_MODEL, git: GIT.clean, gauge: 4 }, output: [{ action: 'GitHub Copilot CLI' }], command: '/model' },
      { state: { ...AGENT, model: FIRST_MODEL, git: GIT.clean, gauge: 4 }, picker: pickModel(FIRST_MODEL) },
      { state: { ...AGENT, model: FIRST_MODEL, git: GIT.clean, gauge: 4 }, picker: pickModel(NEXT_MODEL) },
      { state: { ...AGENT, git: GIT.clean, gauge: 4 }, output: [{ target: `Model changed to ${NEXT_MODEL}.` }], command: REQUEST },
      ...agentWork(AGENT),
    ],
  },
];
