// Deletes the traces that are older than TRACE_DAYS: what Langfuse has of them in ClickHouse, the events as they
// came in and the media in the S3 storage, and the media's rows in PostgreSQL. The CronJob <release>-retention
// runs it once a day, in the worker's image for its clients. It uses nothing of Langfuse's own data retention,
// which is a part of the paid edition.
//
// ClickHouse deletes in the background. A deletion that is still running is not asked for again; one that fails
// is said here, and ends the Job with an error.
const { createRequire } = require("node:module");
const { realpathSync } = require("node:fs");
const lib = createRequire(realpathSync("/app/worker/node_modules/@langfuse/shared") + "/retention.js");

const env = process.env;
const days = Number(env.TRACE_DAYS);
if (!Number.isInteger(days) || days < 1) throw new Error("TRACE_DAYS is a number of days");
const before = new Date(Date.now() - days * 24 * 3600 * 1000);

// The column with the time of a row. Data sets, prompts and accounts are people's own work, and stay.
const TABLES = {
  events_full: "start_time",
  events_core: "start_time",
  observations: "start_time",
  traces: "timestamp",
  scores: "timestamp",
  topic_assignments: "unit_start_time",
  topic_assignments_by_trace: "unit_start_time",
  topic_facet_summaries: "unit_start_time",
  blob_storage_file_log: "created_at",
};
// Without these it is a Langfuse that this script does not know.
const NEEDED = ["events_full", "traces"];

async function clickhouse(query) {
  const r = await fetch(`${env.CLICKHOUSE_URL}/?database=${encodeURIComponent(env.CLICKHOUSE_DB)}`, {
    method: "POST",
    body: query,
    headers: { "X-ClickHouse-User": env.CLICKHOUSE_USER, "X-ClickHouse-Key": env.CLICKHOUSE_PASSWORD },
    signal: AbortSignal.timeout(10 * 60 * 1000),
  });
  const text = await r.text();
  if (!r.ok) throw new Error(`ClickHouse: ${text.slice(0, 500)}`);
  return text.split("\n").filter(Boolean).map((line) => JSON.parse(line));
}

async function rows() {
  const all = await clickhouse("SELECT table, name FROM system.columns WHERE database = currentDatabase() FORMAT JSONEachRow");
  const has = (table) => all.some((c) => c.table === table && c.name === TABLES[table]);
  const missing = NEEDED.filter((table) => !has(table));
  if (missing.length > 0) throw new Error(`this Langfuse has no ${missing.join(", ")}: nothing is deleted`);
  const running = await clickhouse(
    "SELECT table, any(latest_fail_reason) AS failed FROM system.mutations WHERE database = currentDatabase() AND NOT is_done GROUP BY table FORMAT JSONEachRow",
  );
  let failed = false;
  for (const table of Object.keys(TABLES).filter(has)) {
    const now = running.find((m) => m.table === table);
    if (now) {
      console.log(`${table}: a deletion is still running${now.failed ? `, and failed: ${now.failed.slice(0, 300)}` : ""}`);
      failed ||= !!now.failed;
      continue;
    }
    const where = `${TABLES[table]} < toDateTime(${Math.floor(before / 1000)})`;
    const [{ n }] = await clickhouse(`SELECT toString(count()) AS n FROM ${table} WHERE ${where} FORMAT JSONEachRow`);
    if (n !== "0") {
      const cluster = env.CLICKHOUSE_CLUSTER_ENABLED === "true" ? " ON CLUSTER default" : "";
      await clickhouse(`ALTER TABLE ${table}${cluster} DELETE WHERE ${where} SETTINGS mutations_sync = 0`);
    }
    console.log(`${table}: ${n} rows`);
  }
  if (failed) throw new Error("ClickHouse could not delete everything");
}

const { S3Client, ListObjectsV2Command, DeleteObjectsCommand } = lib("@aws-sdk/client-s3");
const storage = (of) => ({
  bucket: env[`LANGFUSE_S3_${of}_UPLOAD_BUCKET`],
  prefix: env[`LANGFUSE_S3_${of}_UPLOAD_PREFIX`],
  client: new S3Client({
    region: env[`LANGFUSE_S3_${of}_UPLOAD_REGION`],
    endpoint: env[`LANGFUSE_S3_${of}_UPLOAD_INTERNAL_ENDPOINT`] || env[`LANGFUSE_S3_${of}_UPLOAD_ENDPOINT`],
    forcePathStyle: true,
    credentials: {
      accessKeyId: env[`LANGFUSE_S3_${of}_UPLOAD_ACCESS_KEY_ID`],
      secretAccessKey: env[`LANGFUSE_S3_${of}_UPLOAD_SECRET_ACCESS_KEY`],
    },
  }),
});

async function remove({ client, bucket }, keys) {
  if (keys.length === 0) return;
  const said = await client.send(new DeleteObjectsCommand({ Bucket: bucket, Delete: { Objects: keys.map((Key) => ({ Key })), Quiet: true } }));
  const errors = (said.Errors ?? []).filter((e) => e.Code !== "NoSuchKey");
  if (errors.length > 0) throw new Error(`the storage did not delete ${errors.length} files: ${errors[0].Code} ${errors[0].Message}`);
}

async function events() {
  const from = storage("EVENT");
  let after, n = 0;
  do {
    const page = await from.client.send(new ListObjectsV2Command({ Bucket: from.bucket, Prefix: from.prefix, ContinuationToken: after }));
    const old = (page.Contents ?? []).filter((o) => o.LastModified < before).map((o) => o.Key);
    await remove(from, old);
    n += old.length;
    after = page.IsTruncated ? page.NextContinuationToken : undefined;
  } while (after);
  console.log(`events in the storage: ${n} files`);
}

// A picture that comes again is not uploaded again. So it goes once no newer trace has it, and its row with it.
async function media() {
  const { PrismaClient } = lib("@prisma/client");
  const at = `${env.DATABASE_HOST}:${env.DATABASE_PORT}/${env.DATABASE_NAME}`;
  const db = new PrismaClient({ datasourceUrl: `postgresql://${encodeURIComponent(env.DATABASE_USERNAME)}:${encodeURIComponent(env.DATABASE_PASSWORD)}@${at}` });
  const from = storage("MEDIA");
  try {
    await db.$executeRaw`DELETE FROM trace_media WHERE created_at < ${before}`;
    await db.$executeRaw`DELETE FROM observation_media WHERE created_at < ${before}`;
    let n = 0;
    for (;;) {
      const old = await db.$queryRaw`SELECT id, project_id, bucket_path FROM media m WHERE created_at < ${before}
        AND NOT EXISTS (SELECT FROM trace_media l WHERE l.project_id = m.project_id AND l.media_id = m.id)
        AND NOT EXISTS (SELECT FROM observation_media l WHERE l.project_id = m.project_id AND l.media_id = m.id) LIMIT 500`;
      if (old.length === 0) break;
      await remove(from, old.map((m) => m.bucket_path));
      for (const m of old) await db.$executeRaw`DELETE FROM media WHERE project_id = ${m.project_id} AND id = ${m.id}`;
      n += old.length;
    }
    console.log(`media: ${n} files`);
  } finally {
    await db.$disconnect();
  }
}

(async () => {
  console.log(`traces from before ${before.toISOString()}, ${days} days ago, are deleted`);
  let failed = false;
  // One that fails does not keep the others.
  for (const part of [rows, events, media]) {
    await part().catch((e) => {
      failed = true;
      console.error(`${part.name}: ${e.message}`);
    });
  }
  process.exit(failed ? 1 : 0);
})();
