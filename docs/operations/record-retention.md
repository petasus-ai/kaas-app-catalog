# Record Retention and Log Receivers

The platform keeps its records in the cluster for some days or weeks: who changed what, who signed in, events, the calls to models. To keep them
for years, copy them into an S3 storage outside the cluster. There they can be locked, so that nobody deletes them before their time, and
exported as signed files, for an audit for instance.

**Nothing leaves the cluster until you set it up.**

| Page | What it is for |
|---|---|
| **Cluster Settings** > **Record Retention** | Chosen records, for a time you set, with hashes, signatures and exports |
| **Cluster Settings** > **Log Receivers** | A raw copy of all container logs, events or audit logs, as they come |

## Who may do what

| Who | What |
|---|---|
| The platform's administrator | Adds, changes and removes storages: the platform calls their addresses with their keys |
| Who manages the cluster's settings | Sets the retention policy and the log receivers |
| Who has **Record Export** in a cluster role | Exports records and downloads the files. **Managing the settings does not give this right**, as an export shows who signed in from where |
| Who may read questions and answers | Has them in an export, once they are kept: the platform's administrator alone, until that administrator [chooses others](#questions-and-answers) |
| The person in charge of a service | Exports the questions and answers of that service in its workspace, if the platform's administrator chose so and named them |
| Who may view the cluster's settings | Sees the state, the policy, and that of the storages, but never a key |

## 1. Add a storage

**Record Retention** > **Storage** > **Add Object Storage**. The bucket has to exist. **Turn on Object Lock when you create it, which also turns on
versions: most storages cannot do it later.** Do not set a default retention for the bucket if exports or backups go there too.

The access key needs these rights:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": ["s3:ListBucket", "s3:ListBucketVersions", "s3:GetBucketObjectLockConfiguration"],
      "Resource": "arn:aws:s3:::audit-records"
    },
    {
      "Effect": "Allow",
      "Action": ["s3:GetObject", "s3:GetObjectVersion", "s3:PutObject", "s3:DeleteObject", "s3:DeleteObjectVersion",
                 "s3:GetObjectRetention", "s3:PutObjectRetention"],
      "Resource": "arn:aws:s3:::audit-records/petasus-1a2b3c4d/*"
    }
  ]
}
```

Leave out `s3:BypassGovernanceRetention`, so that this key cannot go around a lock.

- **What is tried.** Before it saves, the console writes, reads and deletes a file, compares it, looks at the clock, and tries to delete a locked file.
  Later it asks every 5 minutes whether the storage answers, and tries all once a day.
- **Used For** says which parts of the platform may use the storage. It cannot be removed, or moved to another address, while one does.
- **Capacity Limit.** S3 does not tell how much is free. From the limit you enter, the console warns at 80%.
- **Clusters can share a bucket,** each with a prefix of its own. The platform writes and deletes nothing under another cluster's prefix.

### What the lock is worth in your storage

The result is in **Deletion Protection**. It was tested with these servers, with the root's own key:

| Storage | A locked file through S3 | Beside S3 |
|---|---|---|
| MinIO, RustFS | Cannot be deleted, and its time cannot be shortened | Who has the server's disks can delete it |
| SeaweedFS 4.48 and 4.59 | The same | **`weed shell`, and whoever reaches the filer, deletes it.** The lock is only in the S3 server |
| Garage | **Has no Object Lock** | - |

**A lock is only as good as the separation.** Let people who are not the cluster's administrators run the storage, on other servers. The
SeaweedFS that comes with the platform is inside the cluster and is not offered here.

## 2. Set the policy

**Record Retention** > **Retention Policy**.

| Record | What it has | Where from | Proposed |
|---|---|---|---|
| Change Records | Who changed which object, when, from which address, with which result | Audit log | 3 years |
| Permission and Key Records | The same, of roles, members, users and keys | Audit log | 3 years |
| Login Records | Who signed in or failed to, from where | Platform | 2 years |
| Events | Kubernetes events, such as restarts | Log store | 1 year |
| Model Request Records | Time, key ID, user, model, tokens and result of each call | LiteLLM | 1 year |
| Model Approval Records | Which models may run their own code, their hashes, who approved | Platform | 5 years |
| Questions and Answers | What people asked the models, and the answers, masked unless you choose otherwise. **Off until you turn it on** | LiteLLM | 30 days |

**The proposed times are not legal advice.** They follow the times that Korean rules name for access and permission records of systems with
personal data. Which rules apply to you, and to which records, is for your legal department. Have it confirm the times before you lock anything.

A part that the cluster does not have, such as the model service, is shown as not installed. Without the platform's log store and audit log
(`features.lma` and `features.audit`), only the logins and the approvals are there.

### What is never kept

Requests to the platform have passwords in them, and those to models have what people wrote. So a record is put together from named fields, and
**no setting adds more** to it: no body of a request or answer, no key or password, no question and no answer, also not if LiteLLM or Langfuse stores
them. The words of an error are left out too, as they may repeat the question. A key is there by its hash.

Questions to models and answers are a kind of their own, which is off.

Changes made with `kubectl` past the platform's API are not in the audit log of the platform, and so not here.

### Questions and answers

They are off in a new cluster and after an upgrade. Turn them on under **Model Services** > **Settings** > **Records**. The app `litellm` has to be 1.4.4 or later, with
`records.enabled` and `guardrails.enabled`, as the stack LLM Gateway sets them.

| Setting | What it does |
|---|---|
| Services | Keeps the calls of the services you choose, or of all, models outside the cluster included |
| Personal data | **Mask, then store**: what is found is replaced before anything is written. **Do not store when found**: a call in which something is found is not kept at all. **Store the original**: nothing is looked for or replaced |
| Who may read them | The platform's administrator, auditors, the cluster's administrators, or the persons in charge of the services. Only the platform's administrator changes this |

- **They are masked unless the platform's administrator chooses the original text.** The gateway masks resident numbers, cards, secrets, phone numbers and email addresses, and everything that a
  [guardrail policy](model-service-admin.md#guardrails) looks for, before it writes. Where that fails, the call is not kept, and is counted. Masking finds
  patterns. **A name or a story that no policy looks for stays in the text**, so treat what is kept as personal data.
- **The original text** has resident numbers, cards and passwords as people typed them. Only the platform's administrator chooses it, after a
  warning, and the audit log says who did and when. It is for new calls. What was masked stays masked, and what was kept as it was stays so until its
  time ends, also after you choose another setting. It needs a gateway whose `<release>-connection` names `Keep` under `recordsPersonal`.
- **Persons in charge** are named for each service under **Model Services** > **Settings** > **Records**. Each sees an export of the questions and answers of
  their own services on the page of the model requests of the workspace, and nothing of others. They have to be able to open that page. Whoever is taken from the
  list can no longer ask for an export or download one.
- **What is kept:** the texts of chats, completions, messages and responses that were answered with `200`. Images, files, what a model thinks before it
  answers, and what is longer than 200,000 characters of a question or an answer are left out.
- **Where they are:** in the gateway's database until the copy of their hour is in the storage, for 7 days and 1 GB at most, and then in the storage for
  the days you set. Turned off, those in the database are deleted at once, also if they were not copied yet.
- **Auditors** are those with a cluster role that names **Record Body Viewing**, and **Record Export**. No role that comes with the platform names the
  first. Who asks for an export with questions and answers, and each time that somebody takes the files, is in the audit log, without the texts.
- **What this right does not cover:** whoever has the storage's keys, or may run commands in the gateway's project, reaches the texts without the
  platform. Backups of the gateway's database have those of the last hours. Langfuse has its own settings and rights.

### How records are copied

- Each hour is copied ten minutes after its end, and looked at again a day later for what came late.
- A file is read back and compared after it is written. Only then does the hour count as copied.
- A copy that fails is tried again until it works. **The cluster deletes its own records meanwhile**, after 7 days for most (`retentionDays` of the log
  store) and 30 for the calls. Where a storage is away for longer, or the program that makes the records was, the hours that may have gaps are shown.
- Records from before you set the policy are copied too, as far as the cluster still has them.

### Locks

With **Deletion Protection** on, each file is locked for its whole time as it is written.

| Mode | Who can delete a file before its time |
|---|---|
| Compliance | Nobody, through S3, not even the root of the storage. **You cannot either**: neither shorten the time, nor delete a record that should not be there |
| Governance | Who has a key with the right to go around locks |

Turn compliance on when the times are settled. A longer time lengthens the locks at the next daily check. A shorter one counts for new files alone.

### Deleting

Once a day, at 18:00 UTC, a file is deleted if the time of the hour it is from has passed, counted in UTC. It stays if

- the clocks of the cluster and of the storage are more than 5 minutes apart, or the last check was more than 3 days ago, as after a clock that jumped:
  then nothing at all is deleted that day,
- a lock holds,
- the platform did not write it, or it is not as it was written.

**A shorter time is for new records alone.** Those that are there stay for as long as was set when they came, and a longer time is for all. If you turn a
kind off, no new records are copied, and those that are there stay for their time. **Stop Retention** ends all of it, and also the deleting: the files stay.

With **another storage**, new records go there. Those in the old one stay, and are neither exported nor deleted by the platform any more.

### Alerts

The rule group `object-stores` has them, with monitoring on.

| Alert | When |
|---|---|
| `ObjectStoreNotWorking` | The storage has not passed its checks for 15 minutes |
| `ObjectStoreNearlyFull` | More than 80% of the capacity limit is used |
| `RecordsNotKept` | A kind of record is more than 2 hours behind. Act within the days for which the cluster has the records |
| `RecordFilesWrong` | Files are not as they were written: changed, missing before their time, or not signed |
| `LogStoreNearlyFull` | The cluster's own log store has less than 20% of its disks left |
| `LogsSentSlowly` | For 5 minutes, more than 1 in 20 parts of the logs reach a log receiver later than after 30 seconds |
| `LogsNotSent` | A log receiver takes nothing for 10 minutes, and the collectors try again and again |

### When the storage is away

Calls to models go on, and their records wait in the gateway's database. Where no call may go without its record, choose **Block model calls** under **Model Services**
> **Settings** > **Records**. It is never on by itself.

- **The services stop** when the storage takes no records for a minute: each call gets `503` with the code `records_unavailable`. They go on within half a minute
  after it takes them again.
- **If the platform itself is down, or does not reach the gateway,** the calls go on after 5 minutes at most, and their records wait. So the storage
  stops the services, and a failure of the platform does not.

## 3. Export

**Record Retention** > **Export History** > **Export**. Choose the kinds, the days and say what it is for. It is made in the background, also when it is large.
The files stay for 30 days, which the policy can change, and are not locked. Who asked for it, why, and who downloaded it stays for 3 years. The export is
in the audit log as well.

The download is one `.tar` with

| File | What it is |
|---|---|
| `Changes-0001.jsonl.gz`, ... | The records, one JSON object in a line. With the format CSV or Parquet it is `.csv.gz` or `.parquet` |
| `manifest.json` | Who, why, which kinds and time, how many records in each file, and **the hours in which records may be missing** |
| `SHA256SUMS` | The hash of each of these files |
| `SHA256SUMS.sig`, `public-key.pem` | The signature of `SHA256SUMS` (ECDSA P-256 with SHA-256), and the key it is checked with |

### Check an export

With tools that every Linux has:

```bash
tar xf export-20261231-w7zpgd.tar
cd export-20261231-w7zpgd
sha256sum -c SHA256SUMS
openssl dgst -sha256 -verify public-key.pem -signature SHA256SUMS.sig SHA256SUMS
```

Each file has to say `OK`, and the last line `Verified OK`. On macOS, use `shasum -a 256 -c SHA256SUMS`.

**The public key in the download proves nothing by itself:** who changes the files can sign them with a key of their own. Compare it with that of the
cluster, which an administrator gets with

```bash
kubectl get recordpolicy default -o jsonpath='{range .status.signingKeys[*]}{.since}{"\n"}{.publicKey}{end}'
```

Better, give the key to the auditors once, before the first export, and let them keep it.

**What the signature says.** The files are as this cluster made them. It does not say that the cluster was honest: the private key is in a Secret of the
platform's namespace, and who can read that can sign. That is why the storage should be run by others, and locked.

### The files in the storage

**File Format** of the policy is JSON Lines or Parquet, which DuckDB, Spark and pandas read without unpacking it all. It is for new files: both are compared,
exported and deleted alike. In Parquet the times are in UTC, and lists are text in JSON. **Do not go back to a version of the platform from before Parquet while
there are such files:** it takes them for files of others, and neither exports nor deletes them.

They are under `<prefix>records/<kind>/<year>/<month>/<day>/`. The name of a file has the hour and its SHA-256. `list.json` has all files of the day, is
signed (`list.json.sig`), and has the hash of the list of the day before, so a day that was taken out is noticed. Each day the platform compares the
newer files and part of the older ones, so that all of a year are read within weeks.

## Log receivers

**Log Receivers** > **Add Log Receiver** > **Object Storage**, on the tab of the container logs, the events or the audit logs. This is for all workloads. It is
another thing than the retention of records:

| | Record Retention | Log receiver |
|---|---|---|
| What | Chosen records, field by field | Everything, as it is, **with what programs write into their logs, and the bodies in the audit log** |
| Twice, or missing | Each record once, gaps are shown | At least once: some come twice after a failure |
| Lock, deleting | By the policy | By the receiver, if you set a retention: see below |
| Export | Signed | None: read the files with your own tools |

- **Use a storage and a key of its own.** The log collector on every node holds the key, so who is root on a node can read it. Give the key the right to
  write (`s3:PutObject`) and those that the console's checks need, and no others.
- **Files come every 10 seconds** from each node, with the lines of all its containers, or earlier when one has 10 MB. Nine nodes make about 78,000 files a day, and
  each is a request that some providers charge for. A receiver from before this version goes on as it did, with a file for each container every so many minutes,
  until you choose 10 seconds.
- **Retention Period.** Files that are older are deleted once an hour. Without one they stay. A shorter time is for new files, and a longer one for all.
- **Deletion Protection** locks each file until the receiver deletes it, in a bucket with Object Lock where the check of the storage found that it holds. The
  platform locks a file within about a minute after it came, as the collectors cannot, and one that comes late after an outage within 6 hours. Until then
  it can be deleted. Files from before you turned it on stay as they are.
- **If the storage is away,** each node keeps up to 5 GB of container logs and as much of audit logs, and up to 512 MB of events. Then the oldest is dropped.
  A receiver from before this version keeps 2 GB, and 512 MB each of the others.
- **Check Connection** sends one line that says it is a test. OpenSearch and Elasticsearch have it in an index of its own, `<prefix>-check`, where the next one
  takes its place. In Kafka and Fluentd it comes to whoever reads there. An account that may only write is no fault.
- The files are `<prefix>logs/containers/2026/12/31/05/*.jsonl.gz`, and `events` and `auditing` beside it. Days and hours are in UTC. They cannot be
  Parquet: the log collector is built without it.
- The tab **Resource Status** of the receiver says when the last file arrived.
- The addresses that the platform refuses for its own calls (those of the cluster itself, loopback, link-local) are checked when you save a storage. The
  collectors look the name up again by themselves later.

## Limits

- One hour is the smallest step: what happened within the last hour is not outside the cluster yet.
- One retention policy for a cluster, with one storage.
- Another cluster does not take the files over. They can be read without the platform.
- An export has at most 2,000 files of 48 MB each. Take a shorter time for more.
