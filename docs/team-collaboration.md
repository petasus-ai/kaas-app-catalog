# Team Collaboration

The stack template `team-collaboration` gives a team one place to talk, to plan and to meet:

- **Mattermost**, a chat with channels, threads and files.
- **OpenProject**, for projects and their tasks, with boards and Gantt charts.
- **Jitsi Meet**, for video meetings in the browser.
- **A small program between them**, `chat-commands`. In a channel of the chat, `/task` makes a task in OpenProject, and `/meet`
  starts a meeting. The other way, a channel gets the news of a project's tasks.

All three are on one hostname, on a route of the cluster's shared gateway. Mattermost and OpenProject each have a PostgreSQL of
three servers. A cluster takes one such stack, in the project `team-collaboration`.

This page is for the user who installs the stack, and for whoever looks after the team's accounts. The stack brings no mail server
and no single sign-on: people have one account in the chat and another in OpenProject.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1 CPU and 4.4 GiB requested; the memory limits add up to 16.5 GiB. Right after the install, about 4 GiB were in use, 2.4 of them by OpenProject |
| Storage | 101 GiB by default, from the default storage class: 10 for each of the six database servers, 20 for the files of the chat, 20 for those of the tasks, and 1 for Jitsi Meet |
| Disk of a node | 1.9 GB of images, compressed, and more once unpacked |
| Nodes | At least one for amd64: Mattermost's image has no other kind |
| Operator | The app `cloudnative-pg`, see below |
| HTTPS | On the shared gateway. Without it, the chat and the tasks work, but browsers give a page no camera and no microphone. |
| UDP | A port that people's browsers reach, for meetings of three or more. See [Meetings of three or more](#meetings-of-three-or-more). |
| Pod Security | Any level: the stack runs under `restricted` |
| Internet | For the images. For meetings of two people in different networks, also the browsers', see [below](#a-cluster-without-the-internet). |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster administrator first assigns a hostname
to the project `team-collaboration`, as [the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for
`git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the stack's PostgreSQL: see
[The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Team Collaboration**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `team-collaboration` does not exist, the stack creates
   it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `team-collaboration.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. It must be what the browser uses. |
   | `videoAccess` | Video access | `ClusterIP` by default, for meetings of two people. See [Meetings of three or more](#meetings-of-three-or-more). |
   | `videoAddress` | Video address | Empty by default. It goes with `videoAccess`. |
   | `chatStorage` | Chat file volume capacity | `20Gi` by default |
   | `taskStorage` | Task file volume capacity | `20Gi` by default |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

   The two capacities count at the first install only: a later change does not resize the volumes.

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its eight tasks are **Healthy**: `address`, `chatdb`, `tasksdb` and `video` start together, then come `chat`
and `tasks`, then `commands` and `route`. OpenProject fills its database at the first start, which takes a few minutes.

The outputs:

| Output | What it is |
|---|---|
| `url` | Mattermost's address, `https://team-collaboration.<domain>/chat/`. The bare hostname leads there too. |
| `tasksURL` | OpenProject's address, `https://team-collaboration.<domain>/tasks/` |
| `chatAdminSecret` | The Secret with the username and password of Mattermost's administrator |
| `tasksAdminSecret` | The Secret with the username and password of OpenProject's administrator |
| `webhookURL` | The start of the address for a project's news, see [News of tasks in a channel](#news-of-tasks-in-a-channel) |

## Sign in

The administrator of the chat is `sysadmin`, and that of the tasks `admin`. Their passwords:

```sh
kubectl -n team-collaboration get secret mattermost-admin -o jsonpath='{.data.password}' | base64 -d; echo
kubectl -n team-collaboration get secret openproject-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

The Secrets hold the first passwords only: one changed on a page is not written back.

**Add people** in both. Nobody gets in without it:

- In Mattermost, click the team's name, **Team**, at the top left, then **Invite people**. Copy the link, and send it to them: whoever
  has it can join.
- In OpenProject, under **Administration > Users and permissions > Users**, make a user with a password, and then add the user to
  projects.

Mattermost's apps for the desktop and for phones ask for the server's address: `https://team-collaboration.<domain>/chat`.

## Use it

### A task from the chat

`chat-commands` writes to OpenProject as the user **Team Chat**, who may do nothing until a project lets it in. That is how you
choose the projects that take tasks from the chat:

1. Open `tasksURL`, sign in, and open the project **Demo project**, which a new OpenProject has.
2. Under **Members**, click **+ Member**, type `Team Chat` and choose it, leave the role **Member**, and click **Add**.
3. In Mattermost, in any channel, type:

   ```
   /task demo-project Order the new chairs
   ```

The channel sees the task's number, with a link to it. In OpenProject, the task says who made it, and in which channel. `/task`
alone lists the projects that take tasks, with the names to type.

Everybody in the team can then make tasks in that project, with an account in OpenProject or without. They cannot read or change
any from the chat.

### News of tasks in a channel

1. In Mattermost, open **Integrations** from the menu at the top left corner, then **Incoming Webhooks**, and add one with a title and
   the channel **Town Square**. Mattermost shows its address, which ends in `/hooks/` and an id of 26 letters and digits.
2. In OpenProject, open **Administration > API and webhooks > Webhooks**, click **+ Webhook**, and give it a name. Its **Payload URL** is
   the output `webhookURL` with that id after it:

   ```
   http://chat-commands.team-collaboration.svc/hooks/<id>
   ```

   Under **Work packages**, choose **Updated** and **Created**, then **Selected projects only** and **Demo project**, and click
   **Create**.
3. Change the status of the task from before. A message in the channel tells of it after about 5 minutes: OpenProject waits that long
   for more changes, to send them as one. **Administration > Emails and notifications > Aggregation** has the time.

If you do this right after the install, the tasks that a new demo project comes with arrive too.

One channel for each project works best: each needs its own two webhooks. Comments of work packages arrive too, if you choose
their event; internal ones do not.

### A meeting

In a channel, type `/meet`, or `/meet Weekly review`. A message with the link **Join** appears. The first who clicks it opens the
room, and is asked for a name.

**Who gets in:** the link **Join** has a pass in it, signed for that one room and for 12 hours. Without such a pass nobody can open a
room, so strangers on the Internet cannot meet on your server. The second address in the message has none: send it to a guest from
outside. The guest waits until one of you is in the room, and then comes in without a pass. Whoever has the link **Join** can use it, so
do not send that one on. After 12 hours, type `/meet` again.

## Meetings of three or more

Two people send picture and sound directly from browser to browser. From the third on, all of it goes over the video bridge of the
stack, by UDP, which the shared gateway does not carry. With the default, `videoAccess: ClusterIP`, a third person can join, and then
nobody sees or hears anybody: there are initials in place of the pictures. The same happens to two people whose networks do not let
their browsers reach each other.

| Your cluster | `videoAccess` | `videoAddress` |
|---|---|---|
| Is bound to a Service Hub | `LoadBalancer`: an address of its own, UDP port 10000 | The external IP address of the Service `jitsi-videobridge` |
| Is not | `NodePort`: UDP port 30100 of every node | The address of a node, as people's browsers reach it |

With `LoadBalancer` the address is there only after the first install. Read it, then change the stack's parameter `videoAddress` to it:

```sh
kubectl -n team-collaboration get service jitsi-videobridge
```

A firewall between the people and the cluster has to let the port through. The change restarts the video bridge, and ends the meetings
that use it.

## A cluster without the Internet

It works, once the images are there. What asks the Internet is turned off: Mattermost's reports, link previews and notifications on
phones, and OpenProject's look for new versions and pictures from gravatar.com.

One thing asks from the browser: before a meeting, it asks a server of Jitsi's makers for its own public address, to reach the
other browser through a router. The server learns the browser's IP address, and nothing of the meeting. Without an answer, meetings
work inside one network, and over the video bridge.

## When you delete the stack

The messages, tasks, files and passwords stay in the project `team-collaboration`, and so do the two databases, which
[run on](postgresql.md#after-you-delete-the-stack). Installing the stack again picks them up. Links from `/meet` go on working until
their time is over, and the webhooks go on by themselves.

To delete everything for good, delete the two databases, then the PVCs and Secrets in the project:

```sh
kubectl -n team-collaboration delete clusters.postgresql.cnpg.io mattermost-db openproject-db
kubectl -n team-collaboration delete pvc,secret --all
```

**A backup** needs, from the same time, the database `mattermost-db` with the volume `mattermost-files`, and the database
`openproject-db` with the volume `openproject-files` and the Secret `openproject`, which has the key of what OpenProject encrypts.
The stack makes none.

## Limits

- **Three servers protect the databases alone.** Everything else has one replica: while its pod starts anew, that part is away. A
  restart of Jitsi Meet ends the meetings.
- **Two accounts for each person.** Single sign-on is in the paid editions of Mattermost and OpenProject.
- **No mail**, until you enter a mail server on the pages of each: Mattermost's **System Console > Environment > SMTP**, and
  OpenProject's **Administration > Emails and notifications**.
- **`/task` and `/meet` are in the first team**, `team`. For another team, make the two commands there under **Integrations > Slash
  Commands**, with the same request URLs as the first ones have.
- **No recording of meetings, and no dial-in by phone.**
- **Up to 250 users** in the chat, by the terms of Mattermost Team Edition, which its makers give no support for.
- **Licenses.** Mattermost's builds of the Team Edition are under the MIT license, OpenProject under the GPL-3.0, and Jitsi Meet under
  the Apache License 2.0.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | The app `cloudnative-pg` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| Mattermost's pod does not start, with `no match for platform` | The cluster has no node for amd64 | Add one |
| `/task` answers that no project takes tasks yet | No project has the user **Team Chat** as a member | See [A task from the chat](#a-task-from-the-chat) |
| A webhook of OpenProject does not arrive | The id at the end of its address is wrong, or the time above is not over | Click the webhook's name in OpenProject: each delivery is there with its answer. `502` means that Mattermost does not know the id. |
| A meeting says `Waiting for a moderator` | The link has no pass, and nobody with one is in the room | Join by the link **Join** in the channel. **Log-in** leads there. |
| A meeting says `Token is expired` | The pass is older than 12 hours | Type `/meet` again |
| Three people are in a meeting, and nobody sees the others | The browsers do not reach the video bridge by UDP | See [Meetings of three or more](#meetings-of-three-or-more) |
| The browser asks for no camera | The page came by `http` | Use HTTPS |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see [the Git server's guide](git-server.md#troubleshooting): the
two templates handle them the same way.
