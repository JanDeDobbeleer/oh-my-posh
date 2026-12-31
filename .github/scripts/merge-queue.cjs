const { execFile } = require('node:child_process');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { promisify } = require('node:util');

const execute = promisify(execFile);
const label = 'merge-ready';
const marker = '<!-- staging-merge-queue -->';
const trustedAuthorId = 2492783;

async function validateRebases({ url, main, staging = main, prs, token }) {
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'omp-merge-queue-'));
  const env = {
    ...process.env,
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_CONFIG_GLOBAL: path.join(directory, 'empty-config'),
    GIT_TERMINAL_PROMPT: '0',
    GIT_CONFIG_COUNT: '0',
  };
  if (token) {
    env.GIT_CONFIG_COUNT = '1';
    env.GIT_CONFIG_KEY_0 = `http.${new URL(url).origin}/.extraheader`;
    env.GIT_CONFIG_VALUE_0 = `AUTHORIZATION: basic ${Buffer.from(`x-access-token:${token}`).toString('base64')}`;
  }
  const git = async (...args) => {
    const result = await execute('git', args, { cwd: directory, env, maxBuffer: 8 * 1024 * 1024 });
    return result.stdout.trim();
  };

  try {
    await fs.writeFile(env.GIT_CONFIG_GLOBAL, '');
    await git('init', '--quiet');
    await git('config', 'core.hooksPath', path.join(directory, 'disabled-hooks'));
    await git('config', 'user.name', 'Staging merge queue');
    await git('config', 'user.email', 'merge-queue@users.noreply.github.com');
    await git('fetch', '--quiet', '--no-tags', url, 'refs/heads/main');
    if (await git('rev-parse', 'FETCH_HEAD') !== main) {
      throw new Error('main changed during preflight; rerun the queue.');
    }
    if (staging !== main) {
      await git('fetch', '--quiet', '--no-tags', url, 'refs/heads/next');
      if (await git('rev-parse', 'FETCH_HEAD') !== staging) {
        throw new Error('next changed during preflight; rerun the queue.');
      }
    }
    await git('checkout', '--quiet', '-b', 'staging', staging);

    for (const pr of prs) {
      await git('fetch', '--quiet', '--no-tags', url, `refs/pull/${pr.number}/head`);
      if (await git('rev-parse', 'FETCH_HEAD') !== pr.head.sha) {
        throw new Error(`#${pr.number} changed during preflight; its owner must rerun CI.`);
      }
      await git('checkout', '--quiet', '-B', 'candidate', pr.head.sha);
      try {
        await git('rebase', 'staging');
      } catch (error) {
        throw new Error(`#${pr.number} cannot rebase onto the preceding PRs; its owner must fix it.\n${error.stderr}`);
      }
      await git('branch', '--force', 'staging', 'HEAD');
    }
  } finally {
    await fs.rm(directory, { recursive: true, force: true });
  }
}

async function requiredChecksPass(github, repo, pr, required) {
  const refs = [...new Set([pr.head.sha, pr.merge_commit_sha].filter(Boolean))];
  const results = new Map();
  for (const ref of refs) {
    const checks = await github.paginate(github.rest.checks.listForRef, {
      ...repo, ref, filter: 'latest', per_page: 100,
    });
    const statuses = await github.paginate(github.rest.repos.listCommitStatusesForRef, {
      ...repo, ref, per_page: 100,
    });
    results.set(ref, { checks, statuses });
  }

  const missing = required.filter(check => {
    const matching = ref => results.get(ref)?.checks.find(run =>
      run.name === check.context && (!check.integration_id || run.app.id === check.integration_id));
    const run = matching(pr.merge_commit_sha) || matching(pr.head.sha);
    if (run) {
      return run.status !== 'completed' || !['success', 'neutral', 'skipped'].includes(run.conclusion) ||
        (check.context === 'CI success' && run.conclusion !== 'success');
    }
    if (check.integration_id) {
      return true;
    }
    const status = refs.toReversed()
      .map(ref => results.get(ref).statuses.find(item => item.context === check.context))
      .find(Boolean);
    return status?.state !== 'success';
  });
  return missing.map(check => check.context);
}

async function hasApprovedHead(github, repo, pr) {
  if (pr.user?.type === 'User' && pr.user.id === trustedAuthorId) {
    return true;
  }
  const reviews = await github.paginate(github.rest.pulls.listReviews, {
    ...repo, pull_number: pr.number, per_page: 100,
  });
  const latest = new Map();
  for (const review of reviews) {
    if (review.user?.type === 'User' && ['APPROVED', 'CHANGES_REQUESTED', 'DISMISSED'].includes(review.state)) {
      latest.set(review.user.id, review);
    }
  }
  for (const review of latest.values()) {
    if (review.state !== 'APPROVED' || review.commit_id !== pr.head.sha) {
      continue;
    }
    const { data } = await github.rest.repos.getCollaboratorPermissionLevel({
      ...repo, username: review.user.login,
    });
    if (data.user?.id === review.user.id && ['admin', 'maintain', 'write'].includes(data.permission)) {
      return true;
    }
  }
  return false;
}

async function runQueue({
  github, context, core, preflight = validateRebases,
  wait = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds)),
}) {
  const repo = context.repo;
  const list = options => github.paginate(github.rest.pulls.list, { ...repo, per_page: 100, ...options });
  const get = async number => (await github.rest.pulls.get({ ...repo, pull_number: number })).data;
  const enableAutoMerge = (pr, head) => github.graphql(`mutation($id: ID!, $head: GitObjectID!) {
    enablePullRequestAutoMerge(input: {pullRequestId: $id, expectedHeadOid: $head, mergeMethod: REBASE}) {
      clientMutationId
    }
  }`, { id: pr.node_id, head });
  const disableAutoMerge = pr => github.graphql(`mutation($id: ID!) {
    disablePullRequestAutoMerge(input: {pullRequestId: $id}) { clientMutationId }
  }`, { id: pr.node_id });
  const mergeOrEnableAutoMerge = async pr => {
    try {
      await enableAutoMerge(pr, pr.head.sha);
      return null;
    } catch (error) {
      // GitHub refuses auto-merge when nothing blocks the PR, as when an earlier run already moved it to next.
      if (!error.errors?.some(item => /is in (clean|unstable) status/.test(item.message))) {
        throw error;
      }
    }
    // Not the default: GitHub rejects a direct merge of workflow changes when the token lacks the workflow scope.
    const { data } = await github.rest.pulls.merge({
      ...repo, pull_number: pr.number, sha: pr.head.sha, merge_method: 'rebase',
    });
    core.info(`#${pr.number} was already mergeable; rebased it into next directly.`);
    return data.sha;
  };
  const ref = async branch => {
    try {
      return (await github.rest.git.getRef({ ...repo, ref: `heads/${branch}` })).data.object.sha;
    } catch (error) {
      if (error.status === 404 && branch === 'next') {
        return null;
      }
      throw error;
    }
  };

  const open = await list({ state: 'open', base: 'main' });
  const active = open.find(pr => pr.head.ref === 'next' && pr.head.repo?.full_name === `${repo.owner}/${repo.repo}`);
  if (active) {
    core.info(`Batch #${active.number} is ${active.draft ? 'paused as a draft' : 'awaiting CI/merge'}; next is frozen.`);
    return;
  }
  const waiting = await list({ state: 'open', base: 'next' });
  const selected = [...open, ...waiting]
    .filter(pr => !pr.draft && pr.labels.some(item => item.name === label))
    .sort((a, b) => a.created_at.localeCompare(b.created_at) || a.number - b.number);
  if (!selected.length) {
    core.info('No merge-ready PRs.');
    return;
  }

  const rules = await github.paginate(github.rest.repos.getBranchRules, {
    ...repo, branch: 'main', per_page: 100,
  });
  const checkRules = rules.filter(rule => rule.type === 'required_status_checks');
  const required = checkRules.flatMap(rule => rule.parameters.required_status_checks);
  if (!required.some(check => check.context === 'CI success')) {
    throw new Error('Before enabling the queue, require CI success on main.');
  }
  const { data: repository } = await github.rest.repos.get(repo);
  if (repository.default_branch !== 'main' || !repository.allow_auto_merge) {
    throw new Error('The queue requires main as the default branch and repository auto-merge enabled.');
  }
  const main = await ref('main');
  const next = await ref('next');
  let staging = main;
  if (next && next !== main) {
    const { data: comparison } = await github.rest.repos.compareCommitsWithBasehead({
      ...repo, basehead: `${main}...${next}`,
    });
    if (!['behind', 'identical'].includes(comparison.status)) {
      const previous = await list({
        state: 'closed', base: 'main', head: `${repo.owner}:next`, sort: 'updated', direction: 'desc',
      });
      if (!previous.some(pr => pr.merged_at && pr.head.sha === next && pr.body?.includes(marker))) {
        staging = next;
      }
    }
  }
  if (staging !== main) {
    core.info('Continuing the existing next branch without resetting its staged changes.');
  }

  const failures = [];
  const prs = [];
  for (const candidate of selected) {
    try {
      const pr = await get(candidate.number);
      if (pr.state !== 'open' || pr.draft || pr.base.ref !== candidate.base.ref ||
          pr.head.sha !== candidate.head.sha || !pr.labels.some(item => item.name === label)) {
        throw new Error('the PR changed or is no longer eligible');
      }
      if (!await hasApprovedHead(github, repo, pr)) {
        core.info(`#${pr.number} has no maintainer approval for its current head; skipping.`);
        continue;
      }
      const missing = await requiredChecksPass(github, repo, pr, required);
      if (missing.length) {
        throw new Error(`required checks are not green: ${missing.join(', ')}`);
      }
      if (pr.mergeable === false) {
        throw new Error(`the PR is not ready to merge (${pr.mergeable_state}); its owner must fix it`);
      }
      prs.push(pr);
    } catch (error) {
      failures.push(`#${candidate.number}: ${error.message}`);
    }
  }
  if (failures.length) {
    throw new Error(`No PRs were staged. Fix every selected PR before retrying:\n${failures.join('\n')}`);
  }
  if (!prs.length) {
    core.info('No approved merge-ready PRs.');
    return;
  }

  await preflight({
    url: `${context.serverUrl}/${repo.owner}/${repo.repo}.git`,
    main, staging, prs, token: process.env.STAGING_TOKEN,
  });
  const template = await fs.readFile('.github/PULL_REQUEST_TEMPLATE.md', 'utf8');
  for (const pr of prs) {
    const live = await get(pr.number);
    if (live.state !== 'open' || live.draft || live.head.sha !== pr.head.sha || live.base.ref !== pr.base.ref ||
        !live.labels.some(item => item.name === label)) {
      throw new Error(`#${pr.number} changed after preflight; nothing was staged.`);
    }
    if (!await hasApprovedHead(github, repo, live)) {
      throw new Error(`#${pr.number} lost maintainer approval; nothing was staged.`);
    }
    const missing = await requiredChecksPass(github, repo, live, required);
    if (missing.length) {
      throw new Error(`#${pr.number} no longer has green checks; nothing was staged.`);
    }
  }
  if (await ref('main') !== main || await ref('next') !== next) {
    throw new Error('main or next changed after preflight; nothing was staged.');
  }

  if (!next) {
    await github.rest.git.createRef({ ...repo, ref: 'refs/heads/next', sha: main });
  }
  if (next && next !== staging) {
    await github.graphql(`mutation($repository: ID!, $before: GitObjectID!, $after: GitObjectID!) {
      updateRefs(input: {repositoryId: $repository, refUpdates: [{
        name: "refs/heads/next", beforeOid: $before, afterOid: $after, force: true
      }]}) { clientMutationId }
    }`, { repository: repository.node_id, before: next, after: main });
  }

  let head = staging;
  for (const pr of prs) {
    if (await ref('main') !== main || await ref('next') !== head) {
      throw new Error('main or next changed during staging; the batch needs maintainer recovery.');
    }
    const live = await get(pr.number);
    if (live.state !== 'open' || live.draft || live.head.sha !== pr.head.sha || live.base.ref !== pr.base.ref ||
        !live.labels.some(item => item.name === label)) {
      throw new Error(`#${pr.number} changed during staging; the batch needs maintainer recovery.`);
    }
    if (!await hasApprovedHead(github, repo, live)) {
      throw new Error(`#${pr.number} lost maintainer approval; the batch needs maintainer recovery.`);
    }
    const missing = await requiredChecksPass(github, repo, live, required);
    if (missing.length) {
      throw new Error(`#${pr.number} lost green checks during staging; the batch needs maintainer recovery.`);
    }
    if (live.auto_merge) {
      await disableAutoMerge(live);
    }
    if (live.base.ref !== 'next') {
      await github.rest.pulls.update({ ...repo, pull_number: pr.number, base: 'next' });
    }
    let merged = await mergeOrEnableAutoMerge(pr);
    if (!merged) {
      core.info(`Waiting for GitHub to rebase auto-merge #${pr.number} into next.`);
    }
    while (!merged) {
      const target = await get(pr.number);
      if (target.base.ref !== 'next' || target.head.sha !== pr.head.sha) {
        if (target.auto_merge && !target.merged_at) {
          await disableAutoMerge(target);
        }
        throw new Error(`#${pr.number} changed while awaiting auto-merge; rerun the queue.`);
      }
      if (target.merged_at) {
        merged = target.merge_commit_sha;
        break;
      }
      if (target.state !== 'open' || !target.auto_merge) {
        throw new Error(`#${pr.number} was closed or its auto-merge was disabled; rerun the queue.`);
      }
      await wait(10000);
    }
    head = merged;
    if (await ref('next') !== head) {
      throw new Error('next changed after a staging merge; the batch needs maintainer recovery.');
    }
  }

  if (await ref('main') !== main || await ref('next') !== head) {
    throw new Error('main or next changed before promotion; the batch needs maintainer recovery.');
  }
  const { data: batch } = await github.rest.pulls.create({
    ...repo, head: 'next', base: 'main', title: 'chore: promote staging batch',
    body: `${template}\n\n${marker}\n\n` +
      'Rebase-merge this staging batch only after all required checks pass.\n\n' +
      (staging !== main ? 'This batch also includes changes already staged on next.\n\n' : '') +
      prs.map(pr => `- #${pr.number} (\`${pr.head.sha}\`)`).join('\n') + '\n',
  });
  await enableAutoMerge(batch, head);
  core.info(`Staged ${prs.length} PRs in #${batch.number}; rebase auto-merge is enabled.`);
}

module.exports = { runQueue, validateRebases };
