# stone

Opinionated CLI for the [Stone Age IoT Platform](https://github.com/stone-age-io).

`stone` complements the web console with command-line ergonomics for the things
the platform actually does: managing tenant resources (things, locations, and
the thing-type contract graph), publishing/subscribing to NATS, reading
JetStream KV, and pulling a tenant's configuration down as a folder of YAML you
can review, diff, and apply back from `git`.

Two names worth keeping straight: **`stone`** (this repo) is the client CLI you
run from a laptop or CI runner; **`stone-age`** is the platform server binary —
the Control Plane — that it talks to.

> **On "GitOps":** `stone apply` is a one-way, additive upsert, not a
> convergence loop. It creates and updates from files, never deletes, and does
> not detect drift until you `pull` again. Reviewable and reproducible, yes; a
> reconciler, no. See [Pull / apply](#pull--apply).

## Quickstart

```sh
# 1) Get the binary -- prebuilt, for the platform you are on
VERSION=0.15.1
curl -sSLO https://github.com/stone-age-io/stone-cli/releases/download/v${VERSION}/stone_${VERSION}_linux_amd64.tar.gz
tar xzf stone_${VERSION}_linux_amd64.tar.gz     # unpacks ./stone, LICENSE, README.md, SKILLS.md

#    linux, darwin and windows are all built, amd64 and arm64 each:
#    https://github.com/stone-age-io/stone-cli/releases/latest
#    Or build it yourself, which needs Go 1.27.5+:  go build -o stone

# 2) Create a context pointing at your platform server
./stone context create local \
    --url http://localhost:8090 \
    --nats-url nats://localhost:4222    # optional, enables per-org nats-context sync

# 3) Log in
./stone auth login          # prompts for email + password
#    In a script: echo "$PW" | ./stone auth login --email you@example.com --password-stdin
./stone auth whoami

# 4) Pick an organization (mirrors users.current_organization on the server,
#    and writes a per-org nats-cli context if --nats-url is set)
./stone org ls
./stone org switch acme                          # by code, name, or id
./stone org switch acme --set-nats-default       # also point `nats` cli at it

# 5) Create resources with typed flags
./stone location create --name "HQ" --code hq
./stone thing-type create --name "Temp Sensor" --code temp-sensor \
    --subject-prefix "telemetry.sensors"
./stone thing create --email s42@example.com --code sensor-42 \
    --type <thing_type_id> --random-password        # password printed to stderr
./stone thing get sensor-42 --fields code,name,location   # read back by code or id

# 6) Or use the declarative workflow
mkdir my-workspace && cd my-workspace && git init
../stone pull --workspace . --set-workspace   # writes <collection>/<code>.yaml
# ...edit any file, commit, then:
../stone apply --dry-run                      # what would be created, and which fields change
../stone apply

# 7) NATS
./stone nats pub demo.hello 'world'
./stone nats pub demo.hello '@msg.json' --js     # JetStream publish
./stone nats sub 'demo.>'
./stone kv put twins device.42 '{"online":true}'
./stone kv watch twins
```

## Configuration

Per-user config lives under the OS config directory — `$XDG_CONFIG_HOME/stone/`
if that is set, otherwise `~/.config/stone/` on Linux,
`~/Library/Application Support/stone/` on macOS and `%LOCALAPPDATA%\stone\` on
Windows. (The nats-cli context files are the exception; see below.)

```
stone/
├── config.yaml             # active_context, output defaults
└── contexts/
    └── local/
        └── context.yaml    # url, auth token, current org, nats context, workspace
```

A `context.yaml`:

```yaml
name: local
url: http://localhost:8090
auth:
  collection: users
  token: eyJ...
  expires: 2026-10-19T03:54:32Z   # from the token's exp claim; informational
  email: admin@example.com
  user_id: abc123xyz0...
current_organization: orgID0000000001   # the id; commands display it as code (name) [id]
nats_context: stone-local      # nats-cli context to connect with; required for NATS commands
workspace: /home/me/my-workspace
```

### Sessions expire, and the server will not tell you

`stone` keeps its token on disk between invocations and nothing refreshes it.
When that token ages out, **PocketBase does not refuse it** — it serves the
request as a guest, every list rule filters the result to nothing, and the
answer is `200` with an empty array. Before this was handled, that looked like:

```
$ stone thing ls
ID  CODE  NAME  TYPE  LOCATION  ACTIVE
$ stone org ls
no organizations visible to this user
$ stone pull
pulled 0 records                            # exit status 0
```

An empty organization and a dead session are indistinguishable from the output.
So the CLI now refuses an expired token before sending it:

```
$ stone thing ls
error: the session for this context expired Thu, 27 Aug 2026 03:54:32 UTC — run: stone auth login
```

`stone auth whoami` reports the same thing without making a request, which is
the fastest way to answer "is it me or is it the server":

```
$ stone auth whoami
...
session:              valid until Fri, 16 Oct 2026 22:10:04 UTC
```

The check reads the token's own `exp` claim, so it works on contexts created
before the CLI recorded one. A token whose expiry cannot be parsed is sent
as-is — "unknown" is not "expired".

## NATS

`stone` reuses the user's existing `nats` cli contexts via
[orbit.go's natscontext](https://github.com/synadia-io/orbit.go) module.

There are two ways to wire it up:

1. **Per-org sync (recommended).** Set `nats_url` on the stone context once
   (via `--nats-url` on `context create` or `org switch`). Then `stone org
   switch <org>` looks up your membership, reads the linked `nats_user`'s
   `creds_file`, writes a fresh creds file under stone's config dir, and writes
   a matching `~/.config/nats/context/stone-<ctx>-<org>.json`.
   The stone context's `nats_context` field is updated to point at it.
   Pass `--set-nats-default` to also update the nats-cli default context.

2. **Manual.** Set `nats_context` in the stone context yourself, pointing
   at any `nats context add` you've already created, or pass
   `--nats-context <name>` on a single command. JetStream domain (if any)
   is honored automatically.

Use `stone nats sync-context` to re-issue the context after a credential is
re-issued (e.g., after `stone nats-user update <id> --regenerate` or `--revoke`).

`stone context show` prints where it expects the context file and flags it as
`MISSING` when it isn't there.

**Context files always live in `~/.config/nats/context/`** (or
`$XDG_CONFIG_HOME/nats/context/`), on Windows and macOS too — that's where the
`nats` cli itself reads them, so the two tools stay interchangeable. If you
upgraded from a version that wrote them elsewhere, `sync-context` moves the file
and tells you what it removed.

If `nats_context` is unset or its file is missing, NATS commands stop with an
error naming the path. They deliberately do **not** fall back to whatever
`nats context select` points at: that fallback connects to an unrelated server
and shows up as a subscription that never receives anything.

### When nats-sync skips

`stone org switch` always switches the org; the NATS sync is a separate
step that can short-circuit. When it does, the output line starts with
`nats-sync: skipped — <reason>`. Reasons in plain English:

- `no NATS URL on this stone context` — set with `--nats-url nats://host:4222`
  on `org switch` or `context create`. Persists once.
- `no membership found for this user+org` — you're acting as an operator
  on an org you aren't a member of. NATS creds are per-membership.
- `membership has no linked nats_user` — the platform's hooks haven't
  provisioned a NATS user for this membership yet.
- `(--no-nats)` — you passed the flag.

Pass `--verbose` to either `stone org switch` or `stone nats sync-context`
to see the user id, membership id, NATS user id, and `creds_file` length
on stderr.

### When `stone nats sub` shows nothing

`sub` prints the server it connected to, so start there — if that URL isn't the
one you expected, your `nats_context` points at the wrong context. Otherwise:

- **The messages are already stored, not still flowing.** `sub` is a core NATS
  subscription: it only shows what is published from now on. To read what a
  stream already holds, use `stone js stream view <stream>`.
- **Your creds can't read that subject.** The server's reply
  (`Permissions Violation for Subscription to ...`) is printed to stderr and
  the command exits; check the `nats_role` on your `nats_user`.
- **Nothing is publishing.** Confirm with `stone js stream ls` — a stream whose
  `MESSAGES` count is climbing has live traffic.

## Pull / apply

`stone pull` writes one YAML file per record into `<workspace>/<collection>/`,
named by the record's natural key — the same keys CRUD lookup uses (`code`,
`name`, `hostname`, …), falling back to `name`, then id. Filename collisions get a `-<id>` suffix. Filenames
are cosmetic: `apply` identifies records solely by the `id` field inside each
file. Org-scoped collections are filtered to the current organization, and so
are memberships (the platform also lists your own memberships in other
organizations).

`pull` writes only what you can apply back. `organizations`, `nats_accounts`
and `nebula_ca` have operator-only update rules, so `pull` skips them unless
you are a Platform Operator (`is_operator` on your user) or a superuser, and
says so on stderr. A workspace pulled as an owner or admin with an earlier
version may hold those directories: delete them, or each file fails on
`apply` with a 404.

`stone apply` walks the workspace (or the paths you pass), groups records into
batches of up to 50, and sends each batch to PocketBase's `/api/batch` endpoint.
Records with an `id` are compared with the server first and PATCHed with only
the fields that differ; a record that matches is not sent at all. Records
without an `id` are POSTed and the returned id is written back into the file
(if that write fails, apply reports a failure, since the next run would create
the record again). Apply is safe to re-run.

`stone apply --dry-run` prints what would be created, and which fields of which
records would be updated, without sending anything.

Apply never deletes, so a record created on the server since your pull would
otherwise be invisible to it. Run over the whole workspace, it lists those as
`no file  things/T-9 [<id>]`, for each collection the workspace has a directory
for. `stone js apply` does the same for streams and buckets.

**Drift checks in CI.** Add `--exit-code` to a dry run, for `stone apply` or
`stone js apply`. It exits 2 when apply would create or update something, 0
when the workspace and the server agree, and 1 on an error, as
`git diff --exit-code` does. `no file` lines do not count:

```sh
stone apply --dry-run --exit-code && stone js apply --dry-run --exit-code
```

**Stale files are refused.** Each pulled file keeps the record's `updated`
time. If someone changes the record after your pull, the server's `updated`
moves on, and an `apply` of that file would put back the old values of every
field you didn't touch. So when a file has something to send and its `updated`
is not the server's, `apply` lists it and sends nothing at all:

```text
1 file(s) are older than the record on the server; nothing was sent.
  my-workspace/things/sensor-42.yaml (file: 2026-11-01 09:00:00.000Z, server: 2026-11-02 14:12:09.511Z)
```

Commit your edits, `stone pull`, put your changes back from `git diff`, and
apply again — or pass `--force` to overwrite the server's change. After each
create or update, `apply` writes the record's new `updated` (and a new record's
id) back into its file; that rewrite drops any comments in the file. A file
with no `updated` — hand-written, or pulled by an older `stone` — is not
checked; pull again to start checking it. The check and the write are two
requests, so a change landing in the instant between them is still overwritten.

Files in a directory that is not a collection (`thing/` for `things/`, or a
nested `things/old/`) are skipped with a `skip` line on stderr. A record whose
`organization` is not the current organization stops apply before anything is
sent — `pull` never clears a workspace, so pulling a second organization into
the same directory leaves the first one's files beside it. Use a workspace per
organization, or pass `--any-org` if you mean it.

**Apply is not all-or-nothing.** The platform leaves batch requests off by
default, and when a batch is refused or one of its records fails, `apply`
re-sends that batch one record at a time so it can name the record that failed.
Records before a failure stay applied. Fix the file and run `apply` again.

The one exception is a batch of creates whose outcome is unknown — a timeout,
a dropped connection, a proxy error page. PocketBase may have committed it, so
`apply` does not re-send it (that would create every record twice). It lists
the files instead: check with `stone <collection> ls`, add the ids of any that
were created, then run `apply` again.

For diff/status/history, put the workspace in `git`.

### Templates: one folder for every organization

A workspace belongs to one organization: its files carry that organization's
ids. `stone apply --template <dir>` applies a folder to whichever organization
is current, so the same folder onboards each one. An application ships its
contract this way (its Thing Types, operations and NATS role), and onboarding
an organization to it is:

```sh
stone org switch acme
stone apply --template contract/ --dry-run
stone apply --template contract/
```

A template file looks like a pulled one without the parts that belong to one
organization:

```yaml
# contract/thing_types/access-door.yaml
code: access-door
name: Access-Controlled Door
subject_prefix: acc.{location}
operations:          # operation names, not ids
  - publish_door_decision
  - subscribe_door_grant
```

- **Records are matched by key**, the one CRUD lookup uses: a Thing Type by
  `code` (ignoring case), an operation or a NATS role by `name`. A file with no
  key is refused, and so is one with `id`, `updated`, `created` or
  `organization`.
- **Relations hold keys**, resolved in the current organization. Collections go
  in dependency order, so operations exist before the Thing Type that names
  them.
- **Existing records get the fields that differ; missing ones are created.**
  The key itself is never rewritten. There is no stale check: the template is
  the contract, and applying a newer one is how an organization moves to it.
- **Nothing is written back and nothing is deleted.** Records the template
  does not name are left alone.
- **A template holds definitions:** `thing_types/`, `thing_type_operations/`,
  `nats_roles/` and `location_types/`. Not Things or Locations, whose codes the
  server generates, and not identities, which belong to one organization. A
  file anywhere else is an error, not a skip.
- One request per record, so a failure names its file. A failure stops the
  collections after it, which may point at it.

`--dry-run` and `--exit-code` work as for a workspace, so a scheduled
`stone apply --template contract/ --dry-run --exit-code` tells you when an
organization has drifted from the contract.

**Credentials are not written to the workspace.** PocketBase withholds the
fields the schema marks hidden — every `private_key` and `seed` — but it returns
plenty that is just as sensitive to an owner or admin, and `pull` drops those on
the way to disk:

| Collection | Not written | Why |
| :--- | :--- | :--- |
| `nats_users` | `creds_file`, `jwt`, `public_key`, `active`, `regenerate`, `revoke` | `creds_file` **is** the credential: a user JWT and an nkey seed, the same bytes `stone nats sync-context` writes under `0600` |
| `nebula_hosts` | `config_yaml`, `certificate`, `ca_certificate`, `expires_at`, `renew`, `active`, `revoked_certificates`, `retired_certificates` | `config_yaml` carries the host's Nebula private key inline, and pb-nebula stores it in plaintext. The last two are written by pb-nebula (v0.6.0+), which builds every peer's `pki.blocklist` from them; a stale copy applied back would lift a revocation |
| `things` | `active` | reactivating a device re-enables its credentials (see below) |
| `organizations` | `active` | reactivating an organization lifts its suspension (see below) |
| `nebula_ca` | `certificate`, `expires_at`, `rotate`, `next_certificate`, `previous_certificate`, `rotated_at` | server-generated by a CA rotation |
| `nats_accounts` | `jwt`, `public_key`, `signing_public_key`, `signing_keys`, `active`, `revocations`, and the three key triggers | account key material and operator-only triggers |
| `invites` | `token`, `resend_invite` | the token is a bearer credential that redeems into a membership |
| `locations` | `path` | written only by the server, which overwrites a sent value; moving an ancestor rewrites it |
| `nats_account_exports` | `revocations` | written by pb-nats when a key leaves `allowed_importers`; a stale copy applied back would lift a revocation |

`pull` prints what it left out, per collection. The rest of each list is
server-generated state and action triggers, which do not belong in a
declarative file either: `apply` sends every key in a file that differs from
the server, so a pulled
certificate is a stale value racing whatever the server has rotated to since,
and a pulled trigger re-asserts an action that already happened.

Every `active` flag the platform acts on is omitted for the trigger reason
rather than the secret one. The platform acts on its *change*, so a pulled
`active: true` re-applied after an admin set `false` silently undoes the
decision: a decommissioned Thing comes back with working NATS and Nebula
credentials, a revoked Nebula host gets a new certificate, a suspended NATS
identity is re-minted, and a suspended account or organization is put back on
the NATS server. Earlier versions pulled `things.active`, `nebula_hosts.active`
and `organizations.active`; delete those lines from an existing workspace.

This is a **pull-side** filter. A hand-written `revoke: true` or `active: false`
still applies —
nothing here removes a capability, it only stops the CLI putting secrets on disk
unasked.

> **If you pulled with an earlier version**, those values are already in your
> workspace, and in its git history if you committed it. Treat them as
> disclosed: retire the NATS credentials with `stone nats-user update <username>
> --revoke` (a new key pair, the old one on the account's revocation list —
> `--regenerate` and `nats creds rotate` re-sign for the *same* key and leave the
> leaked file working) and re-issue the
> Nebula hosts (`stone nebula-host update <hostname> --renew`, which mints a
> fresh keypair as well as a certificate), then delete any outstanding invites
> whose token was written out. Scrubbing the files alone does not help once the
> values have been distributed.

**What you get and what you don't.** Apply creates and updates; it never
deletes, and it has no control loop. So the workspace is a snapshot from your
last `pull` plus your edits — not a live mirror of the server. A record someone
created in the console won't be in your workspace until you pull again. Two
people applying different edits to the same record do conflict: the second
`apply` is refused as stale (see above) until they pull, the way `git push` is
refused until you `git pull`.

## Entities supported by typed CRUD

Full CRUD (`ls / get / create / update / delete / edit`):

- Domain: `thing`, `location`, `location-type`, `thing-type`, `thing-type-operation`
- Admin: `organization`, `membership`, `invite`
- NATS: `nats-user`, `nats-role`, `nats-import`, `nats-export`
- Nebula: `nebula-network`, `nebula-host`

Limited CRUD (`ls / get / update / edit` only — auto-provisioned by the platform):

- `nats-account`, `nebula-ca`

Read-only (`ls / get`):

- `activity` — the organization's feed of who changed what. Append-only on the
  platform (all three write rules are nil), so there is nothing to create,
  update or delete. It lists newest-first without being asked, and it is
  excluded from `pull`/`apply`: a declarative workspace has nothing to say about
  a log of what already happened.

`edit` opens `$EDITOR` with the record as YAML and, on save, PATCHes only the
fields you changed. A field you did not touch is not sent, so a change the
server made while the editor was open is kept. Deleting a line does not clear a
field; set it to null or empty instead.

### Lookup by id or natural key

`get`, `update`, `delete`, and `edit` accept either a 15-char PocketBase id or
the entity's natural key: `code` (`thing`, `location`, `location-type`,
`thing-type`, `organization`), `hostname` (`nebula-host`), `nats_username`
(`nats-user`), `email` (`invite`), and `name` for everything else. `membership`
is id-only. Key lookups are scoped to the current organization and exact-match,
except that a `code` ignores case: the platform's code uniqueness does too, so
`ca-9kd-4px` finds `CA-9KD-4PX` and can never find two records. No match fails
with `no <entity> with <key> "<arg>"`, and multiple matches fail with the
candidate ids listed.

`organization` is the one entity with two human keys, and accepts **either**:
its `code` is tried first, then its `name`. Both are unique columns on the
platform, so the keys are tried one at a time rather than OR-ed into a single
query — an organization whose code is `acme` wins over a different one merely
*named* `acme`, deterministically, instead of the lookup being refused as
ambiguous.

`get` (alias `show`) and `ls` take `--fields` for server-side projection; on
`ls` table output the requested fields become the columns. `ls` also takes
`--limit`, which is a single page rather than a truncated fetch — without it,
`ls` pages through every matching record:

```sh
./stone thing get warehouse-hvac --fields code,name,location
./stone nebula-host delete edge-west
./stone thing ls --fields code,name
./stone activity ls --limit 20                          # newest 20, sorted for you
./stone activity ls --filter 'resource_id="<id>"'       # everything done to one record
```

### Relations read as codes, not ids

Table and `get` output print a relation as the target's natural key — the same
key you would type at `get`/`update`/`delete`:

```
$ stone thing ls
ID               CODE       NAME       TYPE         LOCATION  ACTIVE
sii1rtrxtadt2ad  sensor-42  Sensor 42  temp-sensor  hq        true
```

`type` and `location` are relations; before, both columns were 15-char ids.
PocketBase resolves them in the same query via `expand`, so this costs no extra
round trip.

**`-o json` and `-o yaml` are unchanged** — they are the scripting surface and
return exactly what the server sent, relation ids and all. The `expand`
parameter is not even added to those requests, so a pipeline that parses `type`
still gets an id, and `--fields id -o json` remains the way to discover one.
`edit` is also untouched: what it opens in `$EDITOR` is PATCHed back, and a code
in a relation field would be written as one.

The label is the target entity's `LookupKey`, chosen by the collection the
server names in the expanded record — so there is one definition of "the natural
key for this entity" rather than a second one per relation. `users` has no
entity of its own and falls back to `email`, then `name`: PocketBase masks an
auth record's email unless it is your own, so a colleague shows as their name.

A blank cell means the relation is unset **or** you cannot read the target.
Those are deliberately indistinguishable here; `-o json` shows the id either
way.

**Relation flags take the same keys.** `--type`, `--location`, `--network-id`
and the other relation flags accept an id or the target's natural key, resolved
exactly as a positional argument is: `stone thing provision --name Probe
--location hq --type temp-sensor`. The three relations to users (`--owner`, `--user`,
`--invited-by`) stay id-only, because the CLI has no users entity.

### Organizations are addressed by code

```
$ stone org ls
CURRENT  CODE           NAME            ID
*        acme           Acme Industries  r03ixjyfs4fbkp2
         warehouse-ops  Warehouse Ops    id5m2ymebgp4bkd

$ stone org switch warehouse-ops
switched to warehouse-ops (id5m2ymebgp4bkd)
```

The code is the platform's root identifier: globally unique, baked into signed
account JWTs and into the NATS subject namespace, and the value printed on a
sticker. It is what an `ORGANIZATION` relation column shows, and what
`org switch` and `organization get` take — the same rule as everywhere else
here, that the value you see is the value you may type.

The `name` still resolves, for `org switch "Warehouse Ops"` and
`organization get "Warehouse Ops"`. The id is still shown by `org ls` because
`membership create --organization` wants one.


### Auth-collection conveniences

`thing`, `nats-user`, and `nebula-host` are PocketBase auth collections. On create
and on password change, PB requires `passwordConfirm` to match `password` and
`emailVisibility` to be set explicitly. `stone` fills both in for you when a
non-empty `password` is present (typed CRUD, `apply`, and `edit` all benefit).

For non-interactive flows, pass `--random-password` to `create` instead of
`--password`. The CLI generates a 32-char URL-safe password via `crypto/rand`
and prints it once to **stderr**, so stdout stays clean for `jq`:

```sh
./stone thing create --email reader-01@things.example.com --code reader-01 \
    --type <thing_type_id> --random-password -o json 2> reader-01.pw
```

`--password` and `--random-password` are mutually exclusive; exactly one must be
passed.

**Codes (platform ADR 0003).** `--code` is optional on `thing create`,
`location create` and `thing provision`: leave it out and the server generates
one under the type's `--prefix`, like `CA-9KD-4PX`, returned with the record. A
code stencilled on the hardware (`DOOR-1`) is still the right one to pass. A
code is frozen once set, and so is a Thing's or Location's `--type`; a wrong
type is fixed by delete and recreate. Code uniqueness ignores case, so
`stone thing get ca-9kd-4px` finds `CA-9KD-4PX`.

### Provisioning a device in one transaction

`stone thing create` writes an inventory row and nothing else. For real
hardware, prefer:

```sh
./stone thing provision --code gw-01 --name "Gateway 01"     --type gateway --location hq     --nats-mode auto     --nebula-mode auto --nebula-network main --nebula-ip 10.128.0.42
```

This wraps the platform's `POST /api/org/things`, which creates the Thing, its
NATS identity and its Nebula host inside **one server-side transaction**. Doing
it as three separate writes is what the route exists to replace: a failure on the
third left a signed NATS credential and an allocated overlay IP owned by nothing.

**Reading the inventory.** A Thing that runs the history service (or anything
else that needs the organization's Things and Locations by code, name, type and
path) calls the platform's `GET /api/me/inventory`, which refuses it with a 403
until an owner or admin grants it. The route does not take the grant, so set it
afterwards (platform v0.27.0+):

```sh
./stone thing update hist-01 --reads-inventory          # --reads-inventory=false withdraws it
```

**Device-held keys.** Add `--nats-device-key` and `--nebula-device-key` and the
device makes its own key pairs: the platform holds only the public halves, so a
stolen platform database holds no working credential for it. No credential is
issued until the device's agent enrolls its keys. For a device with no agent,
pass the public keys at provision (`--nats-public-key` from `nk -gen user
-pubout`, `--nebula-public-key @host.pub` from `nebula-cert keygen`) or later
with `stone nats-user update <name> --public-key ...` and
`stone nebula-host update <name> --public-key @host.pub`. The choice is made at
provision and cannot be changed. Needs platform v0.21.0 (pb-nats v0.5.0,
pb-nebula v0.8.0).

Each identity takes a mode:

| Mode | Effect |
| :--- | :--- |
| `none` (default) | provision nothing |
| `auto` | mint a new one. NATS uses the org's active account and default role unless `--nats-role` names another; Nebula needs `--nebula-network` and `--nebula-ip` (no address is allocated for you) |
| `link` | attach an existing identity by id (`--nats-user`, `--nebula-host`) |

The email (`<code>@<org-code>.thing.local`) and password are generated
server-side, and the password is printed **once** — it is not retrievable
afterwards. Attaching either identity requires owner or admin; a member may
provision with both modes left at `none`.

`create` is still the right call for workspace-shaped work: `apply` writes
records, not devices.

### Joining an organization you were invited to

```sh
./stone invite accept <token>
./stone org switch warehouse-ops       # by code, name, or id; syncs the NATS context too
```

`accept` wraps the platform's `POST /api/org/invites/accept`. The token is the
`?token=` value from the invitation link, not the invite record's id, and the
invitation is matched to you by email address — so this only ever redeems one
issued to you.

Redeeming sets your `current_organization` **only if it was blank**: joining a
second organization does not move you out of the one you are working in. That is
why `org switch` is the next step rather than something `accept` does for you —
it is also what writes the nats-cli context for the new membership, which has no
creds on disk until it runs.

The other side of the flow is ordinary CRUD: `stone invite create --email … --role member`
issues one, `stone invite ls` shows what is outstanding, and
`stone invite update <email> --resend-invite` mails it again with a fresh token.

## Credential lifecycle

Five distinct operations, easy to confuse. They are not interchangeable.

| Goal | Command |
| :--- | :--- |
| Re-sign **my own** credential | `stone nats creds rotate` |
| Re-sign **someone else's** credential | `stone nats-user update <username> --regenerate` |
| **Replace a leaked** credential | `stone nats-user update <username> --revoke` |
| **Suspend / reactivate** an identity | `stone nats-user update <username> --active=false` (`=true` to reactivate) |
| **Decommission the device** | `stone thing update <code> --active=false` |

**Rotation is not revocation.** `rotate` and `--regenerate` re-sign a JWT for the
**same** key, so the old credential keeps working until it expires. After a
suspected compromise, `--revoke` is the one that bites: it generates a new key
pair, adds the old public key to the account's revocation list and re-signs the
account JWT, so NATS rejects every copy of the old credential immediately and
permanently — and it issues a **working replacement** in the same step. The
identity stays active; deliver the new `.creds` to whoever should hold it.

**Suspending is `--active=false`.** pb-nats revokes the key and deliberately
issues nothing back, so the identity has no working credential at all.
`--active=true` reactivates it with a fresh JWT issued after the revocation
cutoff; the old copies stay dead. While suspended, the identity's own
`nats creds rotate` is refused (`403`) — a re-signed credential would otherwise
lift the suspension. Owner/admin only. `active` is never written by `pull`, for
the reason above.

Deactivating the **device** is the broadest of the five and the one to reach for
when hardware is retired or presumed lost. `--active=false` on a `thing`
signs it out immediately (its existing session token is invalidated,
not just blocked at next login), stops it signing back in, suspends its linked
NATS identity, and blocklists its linked Nebula host across the CA once peer
configs are redeployed. Reactivating issues a *fresh* NATS credential — the old
`.creds` stays revoked permanently, so the device must be given the new one.

While the Thing is deactivated, its identities cannot be brought back on their
own. The platform refuses `--active=true`, `--regenerate` and `--revoke` on its
NATS identity, and `--active=true` and `--renew` on its Nebula host, naming the
Thing. Each would hand the device a working credential while the Thing still
says it is cut off. Reactivating the Thing is the way back.

Owner/admin only. `pull` never writes `active`, but `apply` sends one written by
hand: `active: false` in a workspace file decommissions real hardware.

## NATS roles

- **An empty permission list grants nothing.** Since pb-nats v0.3.0 (platform
  v0.10.0), a direction that neither the role nor the user's own permissions
  allow is signed as a deny of everything. It used to be signed as everything.
  For full access write `[">"]`. A role that sends requests needs `_INBOX.>` on
  subscribe, unless it already has `>`.
- **A limit of 0 is refused** (platform v0.11.0). NATS reads 0 as zero, so a
  role with `max_subscriptions` 0 signed a credential that was disconnected as
  soon as it connected. Leave a limit out, or pass `-1`, for no per-user limit;
  the account limit still applies.
- **A workspace pulled before platform v0.11.0 may hold `0` limits** on roles
  created without them. `apply` now fails on those records. Pull again — the
  upgrade turned them into `-1` — or change them to `-1` by hand.

## Organization NATS account keys

```sh
stone nats account-keys add-signing              # routine rotation; existing user JWTs stay valid
stone nats account-keys remove-signing <pubkey>  # the last remaining key cannot be removed
stone nats account-keys rotate                   # EMERGENCY: purges all keys, invalidates every user JWT
```

Owner/admin, scoped to your active organization. These are routes rather than
record writes because `nats_accounts.updateRule` is operator-only — the record
mixes tenant-triggerable fields with the account limits and the signed account
JWT. The route takes no record id, so it cannot be aimed at another tenant.

Reach for `add-signing` for routine rotation. `rotate` is the response to a
suspected key compromise: every credential in the account must be re-minted
afterwards.

## JetStream streams (`stone js stream`)

```sh
./stone js stream ls
./stone js stream info <name>
./stone js stream view <name> --last 20                  # most recent N messages (newest first)
./stone js stream create twins --subject "twins.>" --max-age 24h --storage file
./stone js stream create twins --config stream.yaml      # advanced config (max_age: 24h, ...; a pulled file works)
./stone js stream purge <name>
./stone js stream delete <name>
```

### Stream and bucket config in git (`stone js pull` / `apply`)

```sh
./stone js pull                     # → <workspace>/jetstream/streams/*.yaml, jetstream/kv/*.yaml
./stone js apply --dry-run          # which files would create or update, and which fields
./stone js apply
```

The JetStream counterpart of `stone pull` / `stone apply`, for configuration
only: no messages, no consumers. A stream file is the stream's config with
server defaults left out and durations written as `24h`. A KV bucket is written
as a bucket (`history`, `ttl`, ...) rather than as its `KV_` stream. Object
stores are skipped.

```yaml
# jetstream/streams/EVENTS.yaml
name: EVENTS
subjects:
    - events.>
max_age: 168h
allow_direct: true
organization: <org id>
config_hash: 4c2e12d427298b64
```

A file holds the whole config: a field you delete goes back to the server's
default. Apply never deletes a stream that has no file. `config_hash` plays the
part `updated` plays for records: if the stream changed on the server since the
file was pulled, or was deleted, apply refuses and sends nothing (`--force`
overrides). The server refuses changes it cannot make, such as a new storage
type; apply reports those per file and carries on.

#### Edge sites (`--domain`)

An edge site's NATS leaf node runs its own JetStream, in a domain named after
its Thing's code. `--domain` reaches it through the hub:

```sh
./stone js pull  --domain SITE-01   # → <workspace>/jetstream/domains/SITE-01/{streams,kv}/
./stone js apply --domain SITE-01   # reads jetstream/domains/SITE-01/ by default
```

`--domain` takes the thing's code (any case) or id and looks it up, so a typo
fails at once. Pulled files record `domain: SITE-01`. Apply refuses, before
sending anything, a file whose domain (its `domain` key, or the
`domains/<code>/` directory it is in) is not the one it is connected to. Plain
`stone js apply` reads `jetstream/` and steps over `domains/`.

The hub forwards a request to a leaf only if the leaf's **uplink credential**
(the Thing's own NATS user) may subscribe to it. Its NATS role needs
`$JS.<code>.API.>` or `$JS.*.API.>` on its subscribe list. The demo seed's
`gateway` role has it from platform v0.20.1; a role you wrote yourself, or a
database seeded earlier, may not. Without it, the command stops with an error
that names both causes: the leaf is not connected, or the uplink filters the
request. Your own NATS user also needs to publish to `$JS.*.API.>`.

Changing the role is not enough on its own while the leaf is connected. The
permissions travel in the user JWT the leaf presented when it connected, so
the edge site has to fetch its re-issued credentials (`/api/me/leaf-config`)
and reconnect. Until it does, the error stays the same. Verified against
platform v0.20.0 with the demo seed's `GW-KC-01` leaf.

```sh
stone nats-role update gateway --subscribe-permissions '[..., "$JS.*.API.>"]'
# then, on the edge site, re-sync the leaf config and restart the leaf
stone js pull --domain GW-KC-01     # → jetstream/domains/GW-KC-01/{streams,kv}/
```

To back up stream **data**, use the nats CLI with the context stone writes:

```sh
nats --context stone-<ctx>-<org> stream backup EVENTS ./backups/EVENTS
```

Keep backups out of the git workspace.

## KV (`stone kv`)

All KV operations — bucket lifecycle and per-key data — live under `stone kv`.

```sh
# Bucket lifecycle
./stone kv bucket ls
./stone kv bucket info <name>
./stone kv bucket create twins --history 5 --ttl 720h
./stone kv bucket delete <name>

# Data ops
./stone kv get twins device.42
./stone kv put twins device.42 '{"online":true}'
./stone kv put twins device.42 @./twin.json
./stone kv del twins device.42
./stone kv ls twins                                       # list keys in a bucket
./stone kv watch twins
```

## Nebula

The records are ordinary entities — `stone nebula-ca`, `stone nebula-network`,
`stone nebula-host`. CA rotation is not a record write, and lives under
`stone nebula`:

```sh
stone nebula ca-rotate prepare          # publish trust in a new CA (reversible)
stone nebula ca-rotate commit           # switch issuance, re-sign every active host
stone nebula ca-rotate finish           # drop the outgoing CA
```

**`ca-rotate` takes three steps and the wait between them is the point.** Nebula
verification is mutual — each peer checks the other against its *own* local CA
pool, with no chain and no fallback — and hosts pull their config whenever they
like. So one write carrying both the new trust bundle and the new certificate
splits the mesh: a host that has fetched presents a new-CA certificate to one
that has not, and the handshake fails in *both* directions until propagation
finishes. `prepare` publishes trust and moves no issuance, so it is fully
reversible. `commit` switches issuance and re-signs every active host, with both
CAs trusted throughout. `finish` drops the outgoing CA and is refused while any
active host still holds a certificate signed by it — the refusal names the host.

A CA cannot be renewed, only rotated, so start months ahead of the expiry in
`stone nebula-ca ls`, not weeks.

A network's `cidr_range` is fixed once the network exists: host certificates carry
it, and the platform refuses a change. Create a new network instead.

Requires a platform on **pb-nebula v0.3.0 or newer**. Against v0.2.0 the routes
404 and the newer host flags — `--is-relay`, `--unsafe-networks`,
`--unsafe-routes`, `--preferred-ranges`, `--mtu`, `--tun-device`, `--renew` —
name fields the collection does not have, so PocketBase discards the write and
the command reports success. `--additional-host-ports`, `--advertise-addrs` and
`--local-allow-list` fail the same way before pb-nebula v0.4.0 (platform v0.18.1
pins v0.5.0), and `nats-export --allowed-importers` before pb-nats v0.3.3.

## Limitations

- Apply does not delete server records that are missing locally. Use the
  web UI or `stone <type> delete` for that.
- No JetStream consumer management — the `nats` CLI is better at that.
- `nats-account` and `nebula-ca` are **operator-only for every field**. Both
  `updateRule`s admit no tenant role, so an owner/admin PATCH of any field on
  either collection returns 404. The legitimate tenant operations live behind
  routes instead: `stone nats account-keys` and `stone nebula ca-rotate`.
- Locations' `floorplan`, things' and locations' `photo`, and organizations'
  `logo` are file fields; the CLI has no upload path for them. Use the console.

## AI assistant integration

`stone` ships a capability surface aimed at AI assistants that can shell out to
the CLI:

- [`SKILLS.md`](./SKILLS.md) — human-readable reference of what the CLI can do,
  bootstrap order, entity surface, NATS sync semantics, and known limitations.
- [`.claude/skills/stone/SKILL.md`](./.claude/skills/stone/SKILL.md) — imperative
  Claude Code skill auto-loaded when the user's request matches its trigger
  description (commands starting with `stone`, "create a thing", "switch org",
  "pull the workspace", etc.).

Both files describe the same surface but with different audiences. Update both
when you change command shapes that an assistant might rely on.

## Development

```sh
go build ./...
go vet ./...
go test ./...
```

Module path: `github.com/stone-age-io/stone-cli`. Go 1.27.5+.

### The entity table is checked against the platform's schema

The field table in `cmd/entity.go` is hand-maintained, not generated — so the
tests compare it against a **vendored copy** of the platform's collection
schema at `cmd/testdata/schema.json`. The copy is generated from a live server,
not copied from the platform's `schema.json`, so it includes the fields pb-nats
and pb-nebula add to their own collections at boot. They fail in both directions: a flag for a
field the platform does not have (PocketBase discards that write and the command
reports success), and a platform field the CLI neither exposes nor records a
reason for.

They also fail on a whole collection the CLI does not model. That gap is how
`activity` shipped in platform v0.8.0 and went unnoticed here: every per-spec
check starts from `entitySpecs`, so a collection with no spec is a collection no
test looks at, and the feature is missing rather than broken. A new collection
now fails until someone writes a spec for it or adds it to `notAnEntity` with
the reason it has none.

When the platform's schema changes, regenerate the copy and run the tests:

```sh
scripts/vendor-schema.sh [platform-checkout]   # default ../platform; ~40 s
go test ./...
```

The script builds the platform, seeds a throwaway database with `init`, starts
`serve` on a free local port, lists every collection as the superuser, and
writes `cmd/testdata/schema.json` and `cmd/testdata/schema-source.txt`. It
needs `go`, `node` and `curl`, and does not need NATS. Point it at a clean
checkout of a platform tag.

A failure then tells you exactly what moved. Add the field to the spec, or add it
to `deliberatelyOmitted` in `cmd/schema_drift_test.go` with the reason — "why is
there no flag for this" is the question that list exists to answer.
`cmd/testdata/schema-source.txt` records which platform version the copy came
from, on a `platform release:` line the release notes read back. The script
writes it from `git describe`.

### Cutting a release

The release body comes from `CHANGELOG.md`, not from commit subjects — the
reasoning in this project lives in paragraphs, and the part an operator needs
(that a flag which used to report success was writing nothing) exists nowhere in
the commit log.

1. Promote `## [Unreleased]` to `## [X.Y.Z] - YYYY-MM-DD` and add the compare
   link at the foot of the file.
2. Refresh `cmd/testdata/schema-source.txt` if the platform moved, including its
   `platform release:` line.
3. Preview the body, which is worth reading before it is public:

   ```sh
   ./scripts/release-notes.sh v0.3.0
   ```

4. Tag and push. `.github/workflows/release.yml` builds the same body, hands it
   to goreleaser with `--release-notes`, and then **reads the published release
   back** to assert it is the one the script built.

That last step is not belt-and-braces. goreleaser exits 0 whether or not it used
the notes file, so a body that silently came out empty looks like a green run;
the platform shipped a release that way once. A tag pushed before `[Unreleased]`
was promoted fails at step 4's script instead, before anything is published.

The CLI versions independently of the platform. They are separate artifacts on
separate cadences, and a matching number would imply a compatibility contract
the code does not make — where a real constraint exists it is narrower than a
version (currently pb-nebula ≥ v0.3.0). The release notes state the platform
release each build was tested against instead.
