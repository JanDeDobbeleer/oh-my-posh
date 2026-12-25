// The homepage terminal's script: what is typed, what it prints and the machine state each prompt
// renders from. scripts/render-hero.mjs turns every state into the prompt oh-my-posh really draws.
//
// Each step is one prompt plus the command typed at it, so a command's effect (a dirty tree, an
// exit code) belongs to the state of the step after it. A step without a command rests on its
// prompt. `tip` renders the default config's tooltip for that command.
const GIT = {
  clean: { status: '\u2261' },
  untracked: { status: '\u2261', working: '?1' },
  modified: { status: '\u2261', working: '~1' },
  untrackedAndModified: { status: '\u2261', working: '?1 ~1' },
  staged: { status: '\u2261', staging: '+1 ~1' },
  ahead: { status: '\u21911', ahead: 1 },
  diverged: { status: '\u21911 \u21931', ahead: 1, behind: 1 },
};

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
      { state: { folder: 'api', git: GIT.clean, language: 'go' }, command: 'cd ../web' },
      { state: { folder: 'web', git: GIT.clean, language: 'node' }, command: 'cd ../models' },
      { state: { folder: 'models', git: GIT.clean, language: 'python' } },
    ],
  },
  {
    id: 'status',
    label: 'Exit codes',
    steps: [
      { state: { folder: 'api', git: GIT.modified, language: 'go' }, command: 'go test ./...', output: ['--- FAIL: TestLogin (0.00s)', 'FAIL    example.com/api/auth    0.012s'] },
      { state: { folder: 'api', git: GIT.modified, language: 'go', code: 1 }, command: 'code auth/login.go' },
      { state: { folder: 'api', git: GIT.modified, language: 'go' }, command: 'go test ./...', output: ['ok      example.com/api/auth    0.011s'] },
      { state: { folder: 'api', git: GIT.modified, language: 'go' } },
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
];
