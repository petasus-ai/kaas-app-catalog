// Runs before Backstage, at each start of its pod, and makes in Gitea what Backstage needs there: an
// account of its own, the organization, a first repository in an organization without any, and the
// OAuth2 application that people sign in with. All of it only where it is missing.
const fs = require('node:fs');
const path = require('node:path');

const env = process.env;
const base = env.GITEA_CLUSTER_URL;
const account = env.GITEA_USERNAME;
const organization = env.GITEA_ORGANIZATION;

const as = (username, password) => async (method, at, body) => {
  const answer = await fetch(`${base}/api/v1${at}`, {
    method,
    signal: AbortSignal.timeout(30000),
    headers: {
      authorization: `Basic ${Buffer.from(`${username}:${password}`).toString('base64')}`,
      'content-type': 'application/json',
    },
    body: body && JSON.stringify(body),
  });
  const text = await answer.text();
  const json = answer.headers.get('content-type')?.includes('json') ? JSON.parse(text) : undefined;
  return { status: answer.status, json, text: text.slice(0, 300) };
};

const need = (what, answer, ...statuses) => {
  if (!statuses.includes(answer.status)) throw new Error(`${what}: ${answer.status} ${answer.text}`);
  return answer.json;
};

async function waitForGitea() {
  for (let i = 0; ; i++) {
    try {
      const { status } = await fetch(`${base}/api/healthz`, { signal: AbortSignal.timeout(5000) });
      if (status === 200) return;
      if (i === 60) throw new Error(`Gitea answers ${status} at ${base}`);
    } catch (e) {
      if (i >= 60) throw e;
    }
    if (i === 0) console.log(`waiting for Gitea at ${base}`);
    await new Promise(r => setTimeout(r, 4000));
  }
}

// The administrator is asked for the account alone, once: the password in that Secret may be an old one later.
async function signIn() {
  const own = as(account, env.GITEA_PASSWORD);
  if ((await own('GET', '/user')).status === 200) return own;
  if (!env.GITEA_ADMIN_PASSWORD) {
    throw new Error(`Gitea does not know the account ${account}, or not with the password of its Secret, and gitea.adminSecret is empty`);
  }
  const admin = as(env.GITEA_ADMIN_USERNAME, env.GITEA_ADMIN_PASSWORD);
  const rights = await admin('GET', '/user');
  if (rights.status !== 200) {
    throw new Error(`Gitea refuses the administrator of the Secret, who has to make the account ${account}: ${rights.status} ${rights.text}`);
  }
  const password = { password: env.GITEA_PASSWORD, must_change_password: false };
  if ((await admin('GET', `/users/${account}`)).status === 404) {
    const email = `${account}@${new URL(env.GITEA_URL).hostname}`;
    need(`making the account ${account}`, await admin('POST', '/admin/users', { username: account, email, ...password }), 201);
    console.log(`made the account ${account}`);
  } else {
    need(`a new password for ${account}`, await admin('PATCH', `/admin/users/${account}`, { login_name: account, source_id: 0, ...password }), 200);
    console.log(`gave the account ${account} the password of its Secret`);
  }
  need(`signing in as ${account}`, await own('GET', '/user'), 200);
  return own;
}

async function makeStarter(gitea) {
  const repos = need('reading the repositories', await gitea('GET', `/orgs/${organization}/repos?limit=2`), 200);
  if (repos.length > 1 || (repos.length === 1 && !(repos[0].name === 'portal' && repos[0].empty))) return;
  const root = path.join(__dirname, 'starter');
  const files = fs
    .readdirSync(root, { recursive: true })
    .filter(f => fs.statSync(path.join(root, f)).isFile())
    .map(f => ({ operation: 'create', path: f, content: fs.readFileSync(path.join(root, f)).toString('base64') }));
  if (repos.length === 0) {
    need('making the repository portal', await gitea('POST', `/orgs/${organization}/repos`, {
      name: 'portal', default_branch: env.GITEA_BRANCH, private: false,
      description: 'The teams and the templates of the portal',
    }), 201);
  }
  need('filling the repository portal', await gitea('POST', `/repos/${organization}/portal/contents`, {
    branch: env.GITEA_BRANCH, message: 'The first teams and a first template', files,
  }), 201);
  console.log(`made the repository ${organization}/portal`);
}

// Gitea gives a new secret at each change, and no other way to read one.
async function prepareSignIn(gitea) {
  const app = {
    name: 'Backstage', redirect_uris: [env.SIGN_IN_REDIRECT],
    confidential_client: true, skip_secondary_authorization: true,
  };
  const apps = need('reading the OAuth2 applications', await gitea('GET', '/user/applications/oauth2?limit=50'), 200);
  const old = apps.find(a => a.redirect_uris.includes(env.SIGN_IN_REDIRECT));
  const { client_id, client_secret } = old
    ? need('a new secret for the OAuth2 application', await gitea('PATCH', `/user/applications/oauth2/${old.id}`, app), 200)
    : need('making the OAuth2 application', await gitea('POST', '/user/applications/oauth2', app), 201);
  const config = fs.readFileSync(path.join(__dirname, 'envoy.yaml'), 'utf8')
    .replace('CLIENT_ID', client_id).replace('CLIENT_SECRET', client_secret).replace('COOKIE_KEY', env.SIGN_IN_COOKIE_KEY);
  fs.writeFileSync('/run/sign-in/envoy.yaml', config);
  console.log('the sign-in with Gitea is ready');
}

(async () => {
  await waitForGitea();
  const gitea = await signIn();
  if ((await gitea('GET', `/orgs/${organization}`)).status === 404) {
    need(`making the organization ${organization}`, await gitea('POST', '/orgs', { username: organization }), 201);
    console.log(`made the organization ${organization}`);
  }
  if (env.GITEA_STARTER === 'true') await makeStarter(gitea);
  if (env.SIGN_IN_REDIRECT) await prepareSignIn(gitea);
})().catch(e => {
  console.error(e.cause ? `${e.message}: ${e.cause.message}` : e.message);
  process.exit(1);
});
