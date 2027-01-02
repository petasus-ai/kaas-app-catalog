# ERP with Analytics

The stack template `erp-analytics` runs a company on one program, and draws charts from what happens in it:

- **ERPNext** has the accounts, sales, purchases, stock, manufacturing and projects.
- **Apache Superset** draws charts and dashboards from ERPNext's tables: what sells, what is in stock, who owes what.
- **MariaDB** holds ERPNext's data. **PostgreSQL**, on three servers, holds Superset's own: its dashboards and users.

Both pages are on one route of the cluster's shared gateway, Superset's under `/superset`. Superset signs in to MariaDB as a user of
its own, `reader`, who can change nothing there, and sees the tables of the business, not those with users, passwords and employees.

A cluster takes one, in the project `erp-analytics`, for one company or for several that belong together.

This page is for the user who installs the stack.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.8 CPUs and 3.5 GiB requested; the memory limits add up to 16.9 GiB. With `dbReplicas` at `1`, 0.6 CPUs and 3 GiB. |
| Storage | 46 GiB by default, from the default storage class: 20 for ERPNext's database, 10 for its files, 1 for its waiting work, and 5 for each of the three servers of Superset's database |
| Disk of a node | 2.6 GB of images, compressed, and more once unpacked |
| Operator | The app `cloudnative-pg`, see below |
| Pod Security | Any level, also `restricted` |
| Internet | For nothing but the images, and the mail server if yours is there |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `erp-analytics`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs
Superset's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **ERP with Analytics**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `erp-analytics` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `erp-analytics.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `dbStorage` | Database volume capacity | `20Gi` by default, for all that ERPNext knows. |
   | `fileStorage` | File volume capacity | `10Gi` by default, for the files people add, and the backups you make. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for Superset's PostgreSQL alone. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

   The two capacities count at the first install only: a later change does not resize the volumes.

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `erpdb`, `supersetdb`, `erpnext`, `rights`, `superset` and `route`, are **Healthy**.
That takes about three minutes once the images are there, and those are large. ERPNext makes its tables at the first start, which nothing shows but the log
(`kubectl logs -n erp-analytics deploy/erpnext -c setup -f`). Until then the task `erpnext` waits, and may show a failure after 15
minutes that goes away by itself.

The outputs:

| Output | What it is |
|---|---|
| `url` | ERPNext's address |
| `analyticsURL` | Superset's address |
| `adminSecret` | The Secret with the `username` and `password` of ERPNext's administrator |
| `analyticsAdminSecret` | The Secret with the `username` and `password` of Superset's administrator |
| `clusterURL` | ERPNext's address inside the cluster, for its API |

## Sign in

ERPNext's administrator is `Administrator`, and Superset's is `admin`:

```sh
kubectl get secret erpnext-admin -n erp-analytics -o jsonpath='{.data.password}' | base64 -d; echo
kubectl get secret superset-admin -n erp-analytics -o jsonpath='{.data.password}' | base64 -d; echo
```

The two do not know each other's users. A password changed there is not written back to its Secret.

## The first start of ERPNext

Sign in at `url` as `Administrator`. ERPNext asks four things, once, each followed by **Continue**:

1. The language, the country, the time zone and the currency.
2. Your name, email and a password: this makes your own account, with all rights in ERPNext. Work with that one from then on.
3. What your company does, and the parts of ERPNext it wants.
4. The company's name and abbreviation, and its chart of accounts, which comes from the country. **Complete Setup** ends it.

Take care with the country, the currency and the chart of accounts: they are hard to change once there are bookings.

## A sale, and a chart of it

In ERPNext:

1. Open **Stock > Item** and add one: the **Item Code** `Coffee`, the **Item Group** `Products` and the **Standard Selling Rate** `4`.
   Click **Save**.
2. Open **Accounts > Sales Invoice** and add one. As the **Customer** type `Cafe Example`, choose **Create a new Customer**, and **Save** it.
   In the row under **Items** choose `Coffee`, with the quantity `250`. Click **Save**, then **Submit**, and **Yes**.

In Superset, at `analyticsURL`:

1. Open **SQL > SQL Lab**, and choose the database **ERPNext** at the top left if it is not there already. Enter this, and click **Run**:

   ```sql
   SELECT i.item_code AS item, s.posting_date AS day, s.customer, i.qty, i.base_net_amount AS sales
   FROM `tabSales Invoice` s JOIN `tabSales Invoice Item` i ON i.parent = s.name
   WHERE s.docstatus = 1
   ```

   The result has the coffee. `docstatus` is `0` for a draft, `1` for what is submitted and `2` for what is cancelled.
2. Click the table icon, **Save dataset**, beside **Run**. Name it `Sales`, and click **Save & Explore**, which opens it in a new tab.
3. Choose **Bar Chart**. As the **X-axis** take `item`. Under **Metrics**, open **Simple**, take the column `sales` and the aggregate `SUM`,
   and click **Save**. Click **Create chart**.
4. Click **Save** at the top right, name the chart, type the name of a new dashboard, and click **Save & go to dashboard**.

Make another invoice, and it is on the dashboard within five minutes: Superset keeps a chart's numbers for that long. **Refresh
dashboard**, under the three dots at the top right, asks at once.

## Where things are

Each kind of document in ERPNext has a table with its name after `tab`, spaces included, so write it in backticks. The rows inside a
document, such as an invoice's items, have a table of their own, whose `parent` is the document's `name`.

| Table | What is in it |
|---|---|
| `tabSales Invoice`, `tabSales Invoice Item` | What you sold. `outstanding_amount` is what is not paid yet. |
| `tabPurchase Invoice`, `tabPurchase Invoice Item` | What you bought |
| `tabSales Order`, `tabDelivery Note`, `tabPurchase Order` | What is ordered, and what went out |
| `tabBin` | What is in stock now, for each item and warehouse, in `actual_qty` |
| `tabStock Ledger Entry` | Each movement of the stock |
| `tabGL Entry` | Each booking in the accounts |
| `tabItem`, `tabCustomer`, `tabSupplier` | The names and groups of these |

Amounts that begin with `base_` are in the company's currency, the others in that of the document.

## What Superset can see

The user `reader` may read the tables of ERPNext's modules for accounts, assets, buying, selling, CRM, stock, manufacturing,
subcontracting, projects, quality, maintenance and support. **Everybody who may use the connection in Superset can see all of them**, the
accounts too: what ERPNext lets a person see does not count there. Give accounts, and Superset's roles, to those who may.

Out of its reach are the users, sessions, passwords and keys, the settings, the employees, and the tables `tabBank` and
`tabAppointment`, which have keys. To add another table, such as `tabAddress` with the addresses of customers and suppliers:

```sh
kubectl exec -n erp-analytics erpnext-db-0 -- bash -c \
  'MYSQL_PWD=$MARIADB_ROOT_PASSWORD mariadb -uroot -e "GRANT SELECT ON erpnext.\`tabAddress\` TO reader"'
```

The same is needed for a kind of document that you make yourself, and for one that a later version of ERPNext brings. Do not do it
with `tabUser`, `tabSessions`, `tabSingles` or `__Auth`: with those, somebody could sign in to ERPNext as another.

## From programs

ERPNext has a REST API. Make a user for the program, open it, and under **Settings > API Access** click **Generate Keys**. This makes a
customer, and lists invoices:

```sh
KEYS=<API key>:<API secret>
curl -u "$KEYS" https://erp-analytics.c1.example.org/api/resource/Customer \
  -H 'Content-Type: application/json' -d '{"customer_name": "Cafe Two"}'
curl -u "$KEYS" --get 'https://erp-analytics.c1.example.org/api/resource/Sales%20Invoice' \
  --data-urlencode 'fields=["name","customer","grand_total"]'
```

Programs in the cluster can use `clusterURL`.

## Mails

ERPNext sends no mail until it has an account of your mail server, under **Email Account**. Search for it at the top. Until then it can
send no invoice, and no link to a person who forgot a password: an administrator sets a new one on the page of the user.

## Backups

The stack makes none by itself. This writes ERPNext's database, its files and its key into its file volume, and copies them to you:

```sh
kubectl exec -n erp-analytics deploy/erpnext -c web -- bench --site site backup --with-files
kubectl exec -n erp-analytics deploy/erpnext -c web -- tar c -C sites/site/private backups > erpnext-backups.tar
```

Keep the copy outside the cluster, and in a safe place: it has everything, the key too. For Superset's dashboards, see
[Backups](postgresql.md#backups), and keep the Secret `superset-key`, without which Superset cannot read the password of its connection.

## A cluster without the Internet

It works. Superset's pages try to load a picture that counts visitors, from `scarf.sh`; the stack's settings forbid it, and nothing is
missing. Exchange rates come from the Internet: without it, enter them under **Currency Exchange**.

## When you delete the stack

ERPNext's data, the dashboards and the passwords stay in the project `erp-analytics`, and
[Superset's database runs on](postgresql.md#after-you-delete-the-stack). Installing the stack again picks them up.

To delete the data for good, after the stack:

```sh
kubectl delete clusters.postgresql.cnpg.io superset-db -n erp-analytics
kubectl delete pvc data-erpnext-db-0 data-erpnext-valkey-0 erpnext-files -n erp-analytics
kubectl delete secret erpnext-db erpnext-db-reader erpnext-admin erpnext-valkey superset-db superset-admin superset-cache superset-key -n erp-analytics
```

## Limits

- **ERPNext's MariaDB is one server.** When its node fails, ERPNext stops until the server starts on another one, which needs storage that
  can move there. `dbReplicas` is for Superset's database alone.
- **ERPNext and Superset have one replica each.** An upgrade stops ERPNext for a minute or more.
- **Superset's charts ask the database that ERPNext works with.** A heavy query slows down the work: keep to what a chart needs.
- **Superset below a path is new.** Its makers call it a beta. The stack was tested with its pages for SQL, datasets, charts and dashboards.
- **Only ERPNext itself is there**, not other apps for Frappe, such as the one for human resources.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | The app `cloudnative-pg` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| `SELECT command denied to user 'reader'` in Superset | The table is not one of those it may read | See [What Superset can see](#what-superset-can-see) |
| A sale is not in a chart | It is a draft, or the chart is up to five minutes old | **Submit** it, and **Refresh dashboard** |
| The task `erpnext` waits for long | It makes its tables | See its log, as under [Install](#install) |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
