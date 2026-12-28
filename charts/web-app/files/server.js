// The sample of the catalog's web-app: a guest book. The messages are in PostgreSQL. Valkey
// counts the visits, and holds the latest messages for a moment, so that most pages need no
// query. Each of the two is optional, and the page says what is missing.
//
// It keeps nothing in the process, so any number of replicas serve the same page.
import { RedisClient, SQL } from "bun";

const { DATABASE_URL, REDIS_URL, PORT = "8080", HOSTNAME = "" } = process.env;

// The page does not wait for a server that hangs.
class Late extends Error {}
const within = (ms, answer) =>
  Promise.race([answer, Bun.sleep(ms).then(() => Promise.reject(new Late(`no answer in ${ms} ms`)))]);

// The database. The client opens a connection when a query needs one, so it finds the database
// again after a restart. When an answer does not come, it starts again with new connections: one
// to a node that is gone may wait for many minutes.
const openDatabase = () => DATABASE_URL && new SQL(DATABASE_URL, { max: 5, connectionTimeout: 3 });
let db = openDatabase();
async function inDatabase(work) {
  const client = db;
  try {
    return await within(3000, work(client));
  } catch (error) {
    console.error("database:", error.message);
    if (error instanceof Late && client === db) {
      db = openDatabase();
      client.close({ timeout: 0 }).catch(() => {});
    }
    throw error;
  }
}

// Replicas start together: the lock lets one of them make the table at a time.
let hasTable = false;
async function makeTable(sql) {
  if (hasTable) return;
  await sql.begin(async (tx) => {
    await tx`select pg_advisory_xact_lock(20261228)`;
    await tx`create table if not exists guest_book (
      id bigint generated always as identity primary key,
      name text not null,
      message text not null,
      created_at timestamptz not null default now()
    )`;
  });
  hasTable = true;
}

// The cache. The application works without it, only slower: a command that fails gives
// undefined, and so do those of the next seconds, which do not wait for it again.
const cache =
  REDIS_URL && new RedisClient(REDIS_URL, { autoReconnect: false, enableOfflineQueue: false, connectionTimeout: 1000 });
let connecting;
let cacheAway = 0;
async function inCache(command) {
  if (!cache || Date.now() < cacheAway) return undefined;
  const run = async () => {
    if (!cache.connected) await (connecting ??= cache.connect().finally(() => (connecting = undefined)));
    return command(cache);
  };
  try {
    return await within(1000, run());
  } catch (error) {
    console.error("cache:", error.message);
    cacheAway = Date.now() + 3000;
    cache.close();
    return undefined;
  }
}

// The latest messages, from the cache, or from the database and then into the cache.
const LATEST = "guest-book:latest";
async function latest() {
  const cached = await inCache((c) => c.get(LATEST));
  if (cached) return { messages: JSON.parse(cached), from: "the cache" };
  const rows = await inDatabase(async (sql) => {
    await makeTable(sql);
    return sql`select name, message, created_at from guest_book order by id desc limit 20`;
  });
  const json = JSON.stringify(rows);
  await inCache((c) => c.set(LATEST, json, "EX", 10));
  return { messages: JSON.parse(json), from: "the database" };
}

async function page() {
  const visits = await inCache((c) => c.incr("guest-book:visits"));
  let status = 200;
  let book = "<p>No database is set, so there is no guest book. Set the chart's value database.</p>";
  if (db) {
    try {
      const { messages, from } = await latest();
      // What a visitor wrote goes into the page as text, never as HTML.
      const items = messages.map(
        (m) => `<li><b>${Bun.escapeHTML(m.name)}</b> <time>${m.created_at.slice(0, 16).replace("T", " ")} UTC</time>
        <br>${Bun.escapeHTML(m.message)}</li>`,
      );
      book = `<form method="post" action="/">
      <input name="name" placeholder="Name" aria-label="Name" maxlength="50" required>
      <input name="message" placeholder="Message" aria-label="Message" maxlength="500" required>
      <button>Sign</button>
    </form>
    <ul>${items.join("\n") || "<li>No messages yet.</li>"}</ul>
    <p>These messages came from ${from}.</p>`;
    } catch {
      status = 503;
      book = "<p>The database does not answer. Try again in a moment.</p>";
    }
  }
  const count = visits ?? (cache ? "unknown, as the cache does not answer" : "not counted, as no cache is set");
  const html = `<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<title>Guest book</title>
<style>
  :root { color-scheme: light dark; font: 16px/1.5 system-ui, sans-serif }
  body { max-width: 40rem; margin: 3rem auto; padding: 0 1rem }
  input, button { font: inherit; padding: .3rem .5rem }
  li { margin: .8rem 0; overflow-wrap: anywhere }
  time, footer { opacity: .7; font-size: .85rem }
</style>
<h1>Guest book</h1>
<main>
    ${book}
</main>
<footer>Visits: ${count}. Served by ${Bun.escapeHTML(HOSTNAME)}.</footer>
</html>
`;
  return new Response(html, {
    status,
    headers: {
      "Content-Type": "text/html; charset=utf-8",
      "Content-Security-Policy": "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'",
      "Cache-Control": "no-store",
    },
  });
}

async function sign(request) {
  if (!db) return new Response("No database is set.\n", { status: 503 });
  const form = await request.formData().catch(() => new FormData());
  // PostgreSQL takes no NUL character in a text.
  const field = (name, max) => String(form.get(name) ?? "").replaceAll("\0", "").trim().slice(0, max);
  const name = field("name", 50);
  const message = field("message", 500);
  if (!name || !message) return new Response("Give a name and a message.\n", { status: 400 });
  try {
    await inDatabase(async (sql) => {
      await makeTable(sql);
      // The values go to the database apart from the statement, as its parameters.
      return sql`insert into guest_book (name, message) values (${name}, ${message})`;
    });
  } catch {
    return new Response("The database does not answer. Try again in a moment.\n", { status: 503 });
  }
  await inCache((c) => c.del(LATEST));
  return new Response(null, { status: 303, headers: { Location: "/" } });
}

const server = Bun.serve({
  port: Number(PORT),
  maxRequestBodySize: 16 * 1024,
  routes: {
    "/": { GET: page, POST: sign },
    // The process runs. It does not ask the database: a restart would not bring that back.
    "/healthz": () => new Response("ok\n"),
    // It can serve requests: the database, if one is set, answers and has the table.
    "/readyz": async () => {
      try {
        if (db) await inDatabase(async (sql) => (await makeTable(sql), sql`select 1`));
        return new Response("ok\n");
      } catch {
        return new Response("The database does not answer.\n", { status: 503 });
      }
    },
  },
  fetch: () => new Response("Not found\n", { status: 404 }),
});
console.log(`listening on port ${server.port}`);

// Told to stop, finish the requests that have started.
process.on("SIGTERM", async () => {
  await server.stop();
  process.exit(0);
});
