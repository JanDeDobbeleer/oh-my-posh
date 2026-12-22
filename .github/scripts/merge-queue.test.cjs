const assert = require('node:assert/strict');
const { execFile } = require('node:child_process');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const { promisify } = require('node:util');
const { test } = require('node:test');
const { runQueue, validateRebases } = require('./merge-queue.cjs');

const execute = promisify(execFile);
const copy = value => structuredClone(value);

function pull(number, options = {}) {
  return {
    number, node_id: `PR_${number}`, state: 'open', draft: false,
    created_at: `2026-01-${String(number).padStart(2, '0')}T00:00:00Z`,
    user: { id: 2, login: 'contributor', type: 'User' },
    head: { sha: `head-${number}`, ref: `feature-${number}`, repo: { full_name: 'owner/repo' } },
    base: { ref: 'main' }, labels: [{ name: 'merge-ready' }],
    mergeable: true, mergeable_state: 'clean', ...options,
  };
}

function fixture(prs = [pull(1), pull(2)]) {
  const state = {
    prs: copy(prs), main: 'main-sha', next: null, mutations: [], inspected: [],
    green: {}, previous: [], messages: [], strict: false, requireGate: true, preflightCalls: [],
    reviews: Object.fromEntries(prs.map(pr => [pr.number, [{
      user: { id: 1, login: 'maintainer', type: 'User' }, state: 'APPROVED', commit_id: pr.head.sha,
    }]])),
    permissions: { maintainer: 'admin' },
  };
  const methods = {};
  const register = (group, name, handler) => {
    methods[group] ??= {};
    methods[group][name] = handler;
    return handler;
  };
  const find = number => {
    const pr = state.prs.find(item => item.number === number);
    assert.ok(pr, `PR #${number} exists`);
    return pr;
  };
  register('pulls', 'list', async options => {
    if (options.state === 'closed') {
      return copy(state.previous);
    }
    return copy(state.prs.filter(pr => pr.state === 'open' && pr.base.ref === options.base));
  });
  register('pulls', 'get', async options => ({ data: copy(find(options.pull_number)) }));
  register('pulls', 'update', async options => {
    const pr = find(options.pull_number);
    if (options.base) {
      state.mutations.push(`retarget:${pr.number}`);
      pr.base.ref = options.base;
    }
    return { data: copy(pr) };
  });
  register('pulls', 'merge', async options => {
    const pr = find(options.pull_number);
    assert.equal(pr.base.ref, 'next');
    assert.equal(options.sha, pr.head.sha);
    assert.equal(options.merge_method, 'rebase');
    state.mutations.push(`merge:${pr.number}`);
    if (state.rejectMerge === pr.number) {
      return { data: { merged: false, message: 'Not mergeable' } };
    }
    pr.state = 'closed';
    pr.merged_at = '2026-01-31T00:00:00Z';
    state.next = `staged-${pr.number}`;
    return { data: { merged: true, sha: state.next } };
  });
  register('pulls', 'create', async options => {
    assert.equal(options.head, 'next');
    assert.equal(options.base, 'main');
    assert.ok(!options.draft);
    assert.ok(state.preflightCalls[0].prs.every(pr => find(pr.number).merged_at),
      'every selected PR is staged before the promotion PR is created');
    state.mutations.push('create-batch');
    const pr = pull(100, {
      labels: [], body: options.body,
      head: { ref: 'next', sha: state.next, repo: { full_name: 'owner/repo' } },
    });
    state.prs.push(pr);
    return { data: copy(pr) };
  });
  register('git', 'getRef', async options => {
    const sha = options.ref === 'heads/main' ? state.main : state.next;
    if (!sha) {
      throw Object.assign(new Error('Not found'), { status: 404 });
    }
    return { data: { object: { sha } } };
  });
  register('git', 'createRef', async options => {
    assert.equal(options.ref, 'refs/heads/next');
    assert.equal(options.sha, state.main);
    state.mutations.push('create-next');
    state.next = options.sha;
  });
  register('repos', 'get', async () => ({
    data: { node_id: 'REPOSITORY', default_branch: 'main', allow_auto_merge: true },
  }));
  register('repos', 'getBranchRules', async () => [{
    type: 'required_status_checks',
    parameters: {
      strict_required_status_checks_policy: state.strict,
      required_status_checks: [
        ...(state.requireGate ? [{ context: 'CI success', integration_id: 15368 }] : []),
        { context: 'lint', integration_id: 15368 },
      ],
    },
  }]);
  register('repos', 'compareCommitsWithBasehead', async () => ({
    data: { status: state.comparison || 'diverged' },
  }));
  register('repos', 'listCommitStatusesForRef', async () => []);
  register('pulls', 'listReviews', async options => copy(state.reviews[options.pull_number] || []));
  register('repos', 'getCollaboratorPermissionLevel', async options => ({
    data: { permission: state.permissions[options.username] || 'read', user: { id: 1 } },
  }));
  register('checks', 'listForRef', async options => {
    state.inspected.push(options.ref);
    return ['CI success', 'lint'].map(name => ({
      name, app: { id: 15368 }, status: 'completed',
      conclusion: Object.hasOwn(state.green, options.ref) ? state.green[options.ref] : 'success',
    }));
  });
  const github = {
    rest: methods,
    paginate: async (method, options) => method(options),
    graphql: async (query, variables) => {
      if (query.includes('updateRefs')) {
        assert.equal(variables.before, state.next);
        assert.equal(variables.after, state.main);
        state.mutations.push('reset-next');
        state.next = variables.after;
        return;
      }
      if (query.includes('disablePullRequestAutoMerge')) {
        state.mutations.push(`disable-auto:${variables.id}`);
        return;
      }
      const pr = state.prs.find(item => item.node_id === variables.id);
      assert.ok(pr);
      assert.match(query, /mergeMethod: REBASE/);
      assert.match(query, /expectedHeadOid: \$head/);
      assert.equal(variables.head, state.next);
      assert.ok(state.preflightCalls[0].prs.every(pr => find(pr.number).merged_at),
        'auto-merge is never enabled for a partial batch');
      state.mutations.push('enable-auto');
    },
  };
  const args = {
    github,
    context: { repo: { owner: 'owner', repo: 'repo' }, serverUrl: 'https://github.com' },
    core: { info: message => state.messages.push(message) },
    preflight: async options => {
      assert.equal(state.mutations.length, 0, 'preflight precedes every remote mutation');
      state.preflightCalls.push(copy({ main: options.main, prs: options.prs }));
    },
  };
  return { state, args, run: () => runQueue(args) };
}

test('stages the whole batch in creation order and enables rebase auto-merge only after completion', async () => {
  const { state, run } = fixture([pull(2), pull(1)]);
  await run();
  assert.deepEqual(state.preflightCalls[0].prs.map(pr => pr.number), [1, 2]);
  assert.deepEqual(state.mutations.filter(operation => operation.startsWith('merge:')), ['merge:1', 'merge:2']);
  assert.equal(state.mutations.filter(operation => operation === 'create-batch').length, 1);
  assert.ok(state.mutations.includes('enable-auto'));
  const batch = state.prs.find(pr => pr.number === 100);
  assert.match(batch.body, /### Prerequisites/);
  assert.match(batch.body, /### Description/);
  assert.match(batch.body, /<!---/);
  assert.match(batch.body, /- #1 \(`head-1`\)/);
  assert.match(batch.body, /- #2 \(`head-2`\)/);
});

for (const conclusion of ['failure', 'cancelled', 'skipped', null]) {
  test(`preflight inspects every PR and makes no mutations when CI is ${conclusion}`, async () => {
    const { state, run } = fixture([pull(1), pull(2), pull(3)]);
    state.green['head-1'] = conclusion;
    state.green['head-2'] = 'failure';
    await assert.rejects(run, error => {
      assert.match(error.message, /#1: required checks are not green/);
      assert.match(error.message, /#2: required checks are not green/);
      return true;
    });
    assert.deepEqual(state.inspected, ['head-1', 'head-2', 'head-3']);
    assert.deepEqual(state.mutations, []);
    assert.deepEqual(state.preflightCalls, []);
  });
}

test('mergeability failures are collected for every selected PR', async () => {
  const { state, run } = fixture([
    pull(1, { mergeable: false, mergeable_state: 'dirty' }),
    pull(2, { mergeable: null, mergeable_state: 'unknown' }),
    pull(3),
  ]);
  await assert.rejects(run, error => {
    assert.match(error.message, /#1:.*dirty/);
    assert.match(error.message, /#2:.*unknown/);
    return true;
  });
  assert.deepEqual(state.inspected, ['head-1', 'head-2', 'head-3']);
  assert.deepEqual(state.mutations, []);
});

test('only PRs with a current approval from an authorized human maintainer are selected', async () => {
  const { state, run } = fixture([pull(1), pull(2), pull(3), pull(4), pull(5)]);
  state.reviews[1] = [];
  state.reviews[2][0].commit_id = 'older-head';
  state.reviews[3][0].user = { id: 1, login: 'contributor', type: 'User' };
  state.reviews[4][0].user = { id: 1, login: 'maintainer', type: 'Bot' };
  await run();
  assert.deepEqual(state.preflightCalls[0].prs.map(pr => pr.number), [5]);
  assert.deepEqual(state.mutations.filter(operation => operation.startsWith('merge:')), ['merge:5']);
});

test('only the latest substantive review from each maintainer counts', async () => {
  for (const reviewState of ['CHANGES_REQUESTED', 'DISMISSED']) {
    const { state, run } = fixture([pull(1)]);
    state.reviews[1].push({ ...state.reviews[1][0], state: reviewState });
    await run();
    assert.deepEqual(state.mutations, []);
    assert.match(state.messages.at(-1), /No approved merge-ready PRs/);
  }
});

test('the trusted owner can stage their own PR without approval', async () => {
  const { state, run } = fixture([pull(1, { user: { id: 2492783, login: 'JanDeDobbeleer', type: 'User' } })]);
  state.reviews[1] = [];
  await run();
  assert.ok(state.mutations.includes('merge:1'));
});

test('loss of maintainer permission or dismissal of approval after preflight prevents staging', async () => {
  for (const revoked of ['permission', 'review']) {
    const { state, args, run } = fixture();
    args.preflight = async () => {
      if (revoked === 'permission') {
        state.permissions.maintainer = 'read';
        return;
      }
      state.reviews[2][0].state = 'DISMISSED';
    };
    await assert.rejects(run, /lost maintainer approval; nothing was staged/);
    assert.deepEqual(state.mutations, []);
  }
});

test('review or permission API errors fail preflight without remote mutations', async () => {
  for (const unavailable of ['reviews', 'permission']) {
    const { state, args, run } = fixture([pull(1)]);
    if (unavailable === 'reviews') {
      args.github.rest.pulls.listReviews = async () => { throw new Error('Reviews API unavailable'); };
    }
    if (unavailable === 'permission') {
      args.github.rest.repos.getCollaboratorPermissionLevel = async () => {
        throw new Error('Permission API unavailable');
      };
    }
    await assert.rejects(run, /API unavailable/);
    assert.deepEqual(state.mutations, []);
  }
});

test('a check API failure fails preflight but does not stop inspection of the other PRs', async () => {
  const { state, args, run } = fixture([pull(1), pull(2), pull(3)]);
  const listChecks = args.github.rest.checks.listForRef;
  args.github.rest.checks.listForRef = async options => {
    if (options.ref === 'head-2') {
      throw new Error('Checks API unavailable');
    }
    return listChecks(options);
  };
  await assert.rejects(run, /#2: Checks API unavailable/);
  assert.ok(state.inspected.includes('head-3'));
  assert.deepEqual(state.mutations, []);
});

test('a failed ordered rebase preflight leaves all remote branches and PRs untouched', async () => {
  const { state, args, run } = fixture();
  args.preflight = async () => { throw new Error('#2 conflicts with #1'); };
  await assert.rejects(run, /#2 conflicts with #1/);
  assert.deepEqual(state.mutations, []);
  assert.ok(state.prs.every(pr => pr.base.ref === 'main'));
});

for (const changed of ['main', 'head', 'label', 'checks']) {
  test(`a ${changed} change after preflight prevents all remote mutations`, async () => {
    const { state, args, run } = fixture();
    args.preflight = async () => {
      if (changed === 'main') {
        state.main = 'new-main';
      }
      if (changed === 'head') {
        state.prs[1].head.sha = 'new-head';
      }
      if (changed === 'label') {
        state.prs[1].labels = [];
      }
      if (changed === 'checks') {
        state.green['head-2'] = 'failure';
      }
    };
    await assert.rejects(run, /nothing was staged/);
    assert.deepEqual(state.mutations, []);
  });
}

test('a failed staging merge creates no promotion PR and blocks another batch until recovery', async () => {
  const { state, run } = fixture();
  state.rejectMerge = 2;
  await assert.rejects(run, /#2 was not merged/);
  assert.ok(!state.prs.some(pr => pr.head.ref === 'next'));
  assert.equal(state.next, 'staged-1');
  assert.equal(state.prs.find(pr => pr.number === 2).base.ref, 'next');
  assert.ok(!state.mutations.includes('enable-auto'));
  state.mutations = [];
  state.prs.push(pull(3));
  await assert.rejects(run, /next already has open PRs/);
  assert.deepEqual(state.mutations, []);
});

test('an active promotion freezes next and defers new labeled PRs', async () => {
  const { state, run } = fixture([
    pull(1), pull(2, { head: { ref: 'next', sha: 'staged', repo: { full_name: 'owner/repo' } } }),
  ]);
  await run();
  assert.deepEqual(state.mutations, []);
  assert.deepEqual(state.preflightCalls, []);
  assert.match(state.messages[0], /next is frozen/);
});

test('a fork branch named next is not mistaken for the staging branch', async () => {
  const { state, run } = fixture([
    pull(1, { head: { ref: 'next', sha: 'fork-sha', repo: { full_name: 'fork/repo' } } }),
  ]);
  await run();
  assert.ok(state.mutations.includes('merge:1'));
});

test('unpromoted next changes cannot be reset', async () => {
  const { state, run } = fixture();
  state.next = 'unpromoted';
  await assert.rejects(run, /unpromoted changes/);
  assert.deepEqual(state.mutations, []);
});

test('open PRs targeting next require recovery rather than silently abandoning them', async () => {
  const { state, run } = fixture([pull(1), pull(2, { base: { ref: 'next' } })]);
  await assert.rejects(run, /next already has open PRs/);
  assert.deepEqual(state.mutations, []);
});

test('a previously promoted next head is reset using compare-and-swap before the next batch', async () => {
  const { state, run } = fixture();
  state.next = 'old-batch';
  state.previous = [pull(50, {
    merged_at: '2026-01-31', head: { sha: 'old-batch' }, body: '<!-- staging-merge-queue -->',
  })];
  await run();
  assert.equal(state.mutations[0], 'reset-next');
  assert.ok(state.mutations.includes('enable-auto'));
});

test('existing source auto-merge is disabled before retargeting', async () => {
  const { state, run } = fixture([pull(1, { auto_merge: { merge_method: 'rebase' } })]);
  await run();
  assert.ok(state.mutations.indexOf('disable-auto:PR_1') < state.mutations.indexOf('retarget:1'));
});

test('all eligible PRs are staged in creation order', async () => {
  const { state, run } = fixture(Array.from({ length: 12 }, (_, index) => pull(index + 1)).toReversed());
  await run();
  assert.deepEqual(state.preflightCalls[0].prs.map(pr => pr.number),
    Array.from({ length: 12 }, (_, index) => index + 1));
  assert.equal(state.mutations.filter(operation => operation.startsWith('merge:')).length, 12);
});

test('the queue accepts PRs behind main when strict checks are disabled', async () => {
  const { state, run } = fixture([pull(1, { mergeable_state: 'behind' })]);
  await run();
  assert.ok(state.mutations.includes('merge:1'));
});

test('main must require the CI gate before the queue can mutate anything', async () => {
  const { state, run } = fixture();
  state.requireGate = false;
  await assert.rejects(run, /require CI success on main/);
  assert.deepEqual(state.mutations, []);
});

test('failed merge-commit checks override successful head checks', async () => {
  const { state, run } = fixture([pull(1, { merge_commit_sha: 'test-merge' })]);
  state.green['test-merge'] = 'failure';
  await assert.rejects(run, /#1: required checks are not green/);
  assert.deepEqual(state.mutations, []);
});

for (const conflict of [false, true]) {
  test(`local preflight ${conflict ? 'rejects conflicting' : 'accepts compatible'} PRs without changing remote refs`, async t => {
    const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'omp-queue-test-'));
    t.after(() => fs.rm(directory, { recursive: true, force: true }));
    const git = async (...args) => (await execute('git', args, { cwd: directory })).stdout.trim();
    await git('init', '--quiet', '--initial-branch=main');
    await git('config', 'user.name', 'Queue test');
    await git('config', 'user.email', 'queue-test@example.invalid');
    await git('config', 'core.autocrlf', 'false');
    await fs.writeFile(path.join(directory, 'shared.txt'), 'original\n');
    await git('add', '.');
    await git('commit', '--quiet', '-m', 'chore: base');
    const main = await git('rev-parse', 'HEAD');
    const prs = [];
    for (const number of [1, 2]) {
      await git('checkout', '--quiet', '-B', `feature-${number}`, main);
      const filename = conflict ? 'shared.txt' : `file-${number}.txt`;
      await fs.writeFile(path.join(directory, filename), `change-${number}\n`);
      await git('add', '.');
      await git('commit', '--quiet', '-m', `fix: change ${number}`);
      const sha = await git('rev-parse', 'HEAD');
      await git('update-ref', `refs/pull/${number}/head`, sha);
      prs.push({ number, head: { sha } });
    }
    const before = await git('show-ref');
    const result = () => validateRebases({ url: directory, main, prs });
    if (conflict) {
      await assert.rejects(result, /#2 cannot rebase onto the preceding PRs/);
    }
    if (!conflict) {
      await result();
    }
    assert.equal(await git('show-ref'), before);
  });
}
