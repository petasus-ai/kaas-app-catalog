# Customer Support

The stack template `customer-support` gives a team a help desk, and the numbers that show how it goes:

- **Zammad** takes the mails, calls and messages of customers as tickets, which the team shares, answers and closes.
- **Metabase** draws charts and dashboards from those tickets: how many come in, who answers them, how long it takes.
- **PostgreSQL**, one for each of the two, holds the tickets with their attachments, and the questions and dashboards.

Both pages are on one route of the cluster's shared gateway, Metabase's under `/metabase`. Metabase signs in to the ticket
database as a user of its own, `reader`, who can change nothing there, and sees no passwords, no keys and no texts of messages.

A cluster takes one, in the project `customer-support`. It brings no mail server: you connect a mail account of yours.

This page is for the user who installs the stack.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1 CPU and 4.5 GiB requested; the memory limits add up to 13.6 GiB. With `dbReplicas` at `1`, 0.6 CPUs and 3.5 GiB. |
| Storage | 75 GiB by default, from the default storage class: 20 for each of the three servers of the ticket database, and 5 for each of the three of Metabase's |
| Disk of a node | 1.5 GB of images, compressed, and more once unpacked |
| Operator | The app `cloudnative-pg`, see below |
| Pod Security | Any level, also `restricted` |
| Internet | For nothing but the images, and the mail server if yours is there |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `customer-support`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Customer Support**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `customer-support` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `customer-support.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `adminEmail` | Administrator email | You sign in to both with it. No mail is sent to it. The first install only: change it later in Zammad and in Metabase. |
   | `ticketStorage` | Ticket volume capacity | `20Gi` by default, for the tickets and their attachments. It can grow later where the storage class allows it, and not shrink. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `ticketdb`, `metabasedb`, `zammad`, `rights`, `metabase` and `route`, are **Healthy**.
That takes about five minutes, most of them for the images.

The outputs:

| Output | What it is |
|---|---|
| `url` | Zammad's address, for the team and for customers |
| `reportsURL` | Metabase's address, for the reports |
| `adminSecret` | The Secret with the `username` and `password` of Zammad's administrator |
| `reportsAdminSecret` | The Secret with the `email` and `password` of Metabase's administrator |
| `clusterURL` | Zammad's address inside the cluster, for its API |

## Sign in

The address is the same for both, `admin@example.com` unless you changed `adminEmail`, and each has a password of its own:

```sh
kubectl get secret zammad-admin -n customer-support -o jsonpath='{.data.password}' | base64 -d; echo
kubectl get secret metabase-admin -n customer-support -o jsonpath='{.data.password}' | base64 -d; echo
```

Sign in to Zammad at `url`, and to Metabase at `reportsURL`. A password changed there is not written back to its Secret.

## A ticket, and a chart of it

1. In Zammad, click **+** at the bottom left, and make a new ticket: a title, such as `The parcel has not come`, the customer
   `jane@example.com`, whom Zammad makes with it, and a text. Click **Create**.
2. In Metabase, click **New**, then **Question**, and choose **Zammad**, then **Tickets**.
3. Under **Summarize**, click **Pick a function or metric** and choose **Count of rows**. Click **Pick a column to group by**, open
   **State** at the end of the list, and choose **Name**.
4. Click **Visualize**. The bars are the tickets of each state: the one you made, and the example that Zammad brings. Close a
   ticket in Zammad, and refresh the question: it moves to `closed`.
5. **Save** the question, and put it on a dashboard.

What Metabase has to work with:

| Table | What is in it |
|---|---|
| **Tickets** | One row for each ticket: its title, when it came, the minutes to the first answer and to the end, and the fields you add to tickets in Zammad |
| **Ticket States**, **Ticket Priorities**, **Groups**, **Organizations** | The names of what a ticket points to. Metabase follows them by itself, as in step 3. |
| **People** | The name, email, roles and organization of agents and customers. Join it with **Tickets** by **Owner ID** for the agent, or by **Customer ID**. |
| **Tags**, **Tag Items**, **Tag Objects**, **Ticket Time Accountings** | The tags, and the time that agents noted |

The same in SQL, for the tickets of each agent. Click **New**, then **SQL query**:

```sql
SELECT coalesce(nullif(p.name, '-'), 'nobody yet') AS owner, count(*) AS tickets
FROM tickets t LEFT JOIN people p ON p.id = t.owner_id
GROUP BY 1 ORDER BY 2 DESC
```

## Take mails from customers

In Zammad, open the settings with the gear at the bottom left, then **Channels > Email**, and add an account of your mail server:
Zammad fetches its mails as tickets, and sends the answers through it. Until then it can send no mail, so it cannot confirm
the address of a customer who signs up, or send a new password.

Add agents under **Manage > Users**, with the role **Agent**, and people who look at the reports in Metabase, under **Admin settings >
People**. The two do not know each other's users.

**Anybody who reaches the page can sign up as a customer.** To stop that, turn off **New User Accounts** in Zammad, under
**Settings > Security**.

## From programs

Zammad has a REST API. This makes a ticket:

```sh
PASSWORD=$(kubectl get secret zammad-admin -n customer-support -o jsonpath='{.data.password}' | base64 -d)
curl -u "admin@example.com:$PASSWORD" https://customer-support.c1.example.org/api/v1/tickets \
  -H 'Content-Type: application/json' -d '{
    "title": "The lamp is broken", "group": "Users", "customer_id": "guess:sam@example.com",
    "article": {"subject": "The lamp is broken", "body": "It arrived like that.", "type": "web", "sender": "Customer"}
  }'
```

For a real program, make a token of its own in Zammad, in your profile under **Token Access**. Programs in the cluster can use
`clusterURL`.

## What the reports can see

The user `reader` may read the tables above and no others. **Everybody with an account in Metabase can ask them anything**, also in
SQL, and see all tickets' titles and the names and addresses of all customers. Give accounts to those who may.

The texts of the messages are not among them. To give the reports another table, such as `ticket_articles`, which has the texts:

```sh
kubectl exec -n customer-support zammad-db-1 -c postgres -- psql zammad -c 'GRANT SELECT ON ticket_articles TO reader'
```

If it says `read-only transaction`, another server is the main one now: put its name in place of `zammad-db-1`
([see how it is](postgresql.md#see-how-it-is)). Metabase looks for new tables once an hour, or at once with **Admin
settings > Databases > Zammad > Sync database schema**.

Do not do that with `users`, `tokens`, `settings` or `channels`: they have the passwords and the keys of Zammad and of your mail
accounts. That is why there is **People** in place of `users`.

## A cluster without the Internet

It works. Zammad asks its makers for no pictures of people and no places of addresses, and Metabase looks for no newer version.
The backgrounds of Metabase's maps come from openstreetmap.org to the browser: without it, the maps have none.

## When you delete the stack

The tickets, the questions and dashboards, and the passwords stay in the project `customer-support`, and
[the two databases run on](postgresql.md#after-you-delete-the-stack). Installing the stack again picks them up.

To delete the data for good, after the stack:

```sh
kubectl delete clusters.postgresql.cnpg.io zammad-db metabase-db -n customer-support
kubectl delete secret zammad-db zammad-db-reader metabase-db zammad-admin zammad-cache metabase-admin metabase-key -n customer-support
```

**A backup** needs the two databases, and the Secret `metabase-key`, without which Metabase cannot read the password of its connection.
The stack makes none: see [Backups](postgresql.md#backups).

## Limits

- **Zammad and Metabase have one replica each.** Three servers protect the databases alone.
- **The search finds the words of titles and the like, not of the texts and attachments.** That needs Elasticsearch, which the stack does
  not bring, and so do the reports of Zammad itself, for which Metabase is here. In a copy of the template, name yours in the
  app's value `elasticsearch`.
- **The reports ask the main server of the ticket database**, the one that Zammad works with.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | The app `cloudnative-pg` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| `permission denied for table ...` in Metabase | The table is not one of those the reports may read | See [What the reports can see](#what-the-reports-can-see) |
| The third server of a database comes some minutes after the others | It copies the data from the first, which first writes down what it has in memory | Wait. Zammad and Metabase work meanwhile. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
