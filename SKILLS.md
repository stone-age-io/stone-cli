# SKILLS.md

This document describes the `stone` CLI's capability surface for integration with AI assistants and automation. The companion file at `.claude/skills/stone/SKILL.md` is the Claude Code harness version (imperative, auto-loaded when the description matches the user's request); this file is the human-readable reference.

## Scope

`stone` is the CLI for the Stone Age IoT Platform. An assistant that can shell out to `stone` can:

- Manage tenant resources (things, locations, thing-types, memberships, NATS users/roles, Nebula networks/hosts) with typed CRUD.
- Operate declaratively on a YAML workspace via `pull` and `apply` (PocketBase `/api/batch`, up to 50 ops per request, idempotent, no deletes).
- Onboard an organization from an application's contract folder with `stone apply --template contract/`: records matched by code or name in the current organization, relations written as keys, nothing written back, no deletes. Definitions only (thing types, operations, NATS roles, location types).
- Publish, subscribe, request on NATS, including JetStream publish.
- Read and write JetStream KV buckets.
- Administer JetStream streams (`stone js stream`) and KV bucket lifecycle (`stone kv bucket`). Keep stream and KV bucket config in git with `stone js pull` / `stone js apply`. Consumer management is intentionally out of scope — use the `nats` CLI.

The CLI authenticates to a PocketBase server and reuses the user's nats-cli contexts (with per-org sync after `org switch`).

## Required bootstrap

Per-user state lives under `$XDG_CONFIG_HOME/stone/`. Before doing real work, four preconditions must hold; an assistant should check each in order and only fix what is missing:

| Step | Check | Fix |
|---|---|---|
| 1. Context | `stone context ls` | `stone context create <name> --url <server> [--nats-url nats://...]` |
| 2. Auth | `stone auth whoami` — read the `session:` line, not just the exit status | `stone auth login` (interactive; user must supply email/password) |
| 3. Organization | `stone org current` | `stone org ls` then `stone org switch <code>` |
| 4. Workspace (optional, for pull/apply) | check `context.yaml`'s `workspace:` | `stone pull --workspace . --set-workspace` |

Step 2 cannot be automated by an assistant — `auth login` prompts for credentials. Surface it to the user.

**Sessions expire and the server does not say so.** `stone` keeps its token on
disk and nothing refreshes it. PocketBase serves a token it will not accept as a
*guest* rather than refusing it, so every list rule filters the result to nothing
and the answer is `200` with an empty array — an expired session and an empty
organization produce identical output. The CLI now refuses an expired token
before sending it (`the session for this context expired <date> — run: stone
auth login`), and `stone auth whoami` prints a `session:` line. On an older
build, check `whoami` before believing an empty `ls`.

Step 3 is required for any collection the CLI auto-filters by org (the `OrgScoped` flag in `cmd/entity.go`). That covers everything except `organization` and `membership`. `membership` records *do* carry an `organization` relation, but the CLI deliberately doesn't filter them by current org — users typically want to see their memberships across every org they belong to. `organization` access is gated server-side by `is_operator`.

If the user needs NATS, ensure `--nats-url` was passed at step 1 (or re-run `org switch --nats-url ...`). Without it, `org switch` prints `nats-sync: skipped — no NATS URL on this stone context` and downstream `nats`/`kv` commands stop with an error until a context is set.

## Output discipline

All commands accept `--output json|yaml|table` (`-o` short form). Use `-o json` when programmatically consuming output. Table output is for humans and is not stable across versions.

Persistent flags on every command:

- `--context <name>` — override the active context for a single invocation.
- `--output <fmt>` / `-o` — pick format.
- `--debug` — log HTTP requests/responses to stderr (request bodies truncated at 4 KB).

## Entity surface

Verbs `ls / get / create / update / delete / edit` are derived from a single declarative table (`EntitySpec` in `cmd/entity.go`). Name aliases mean `stone thing`, `stone things`, `stone thing_type`, and `stone thing-types` all resolve to the right command.

| Entity | Collection | Org-scoped | Lookup key | Verbs |
|---|---|---|---|---|
| `thing` | `things` | yes | `code` | full |
| `location` | `locations` | yes | `code` | full |
| `location-type` | `location_types` | yes | `code` | full |
| `thing-type` | `thing_types` | yes | `code` | full |
| `thing-type-operation` | `thing_type_operations` | yes | `name` | full |
| `organization` | `organizations` | no | `code`, or `name` | full |
| `membership` | `memberships` | no | — (id only) | full |
| `invite` | `invites` | yes | `email` | full |
| `nats-user` | `nats_users` | yes | `nats_username` | full |
| `nats-role` | `nats_roles` | yes | `name` | full |
| `nats-import` | `nats_account_imports` | yes | `name` | full |
| `nats-export` | `nats_account_exports` | yes | `name` | full |
| `nebula-network` | `nebula_networks` | yes | `name` | full |
| `nebula-host` | `nebula_hosts` | yes | `hostname` | full |
| `nats-account` | `nats_accounts` | yes | `name` | `ls / get / update / edit` |
| `nebula-ca` | `nebula_ca` | yes | `name` | `ls / get / update / edit` |
| `activity` | `activity` | yes | — (id only) | `ls / get` |

`get`, `update`, `delete`, and `edit` take a positional `<id|lookup-key>`: either a 15-char PocketBase id or the entity's lookup key from the table above. Key lookups are scoped to the current organization and exact-match, except that a `code` ignores case (the platform's code uniqueness does too, so a case-folded match cannot find two records); no match fails with `no <entity> with <key> "<arg>"`, and multiple matches fail with the candidate ids listed.

`get` (alias `show`) prints one record. Both `get` and `ls` accept `--fields a,b,c` for server-side projection (PocketBase's `fields` query param); on `ls` table output the requested fields become the columns.

`edit` opens the record as YAML in `$EDITOR` and, on save, PATCHes only the fields you changed. Deleting a line does not clear a field; set it to null or empty instead.

### Field types

| Type | Flag form | Notes |
|---|---|---|
| string, int, bool | `--name foo`, `--validity-years 5`, `--active` / `--active=false` | |
| select | `--capability publish` | validated against a whitelist |
| multiselect | comma-separated list of allowed values | supported by the flag machinery; no entity declares one at present |
| relation | `--type temp-sensor` or `--type abc123def456ghi` | the target's natural key or a 15-char id, resolved like a positional arg; relations to users (`--owner`, `--user`, `--invited-by`) are id-only |
| relation list | `--operations heartbeat,reboot` or repeated flag | each value resolved the same way |
| JSON | `--metadata '{"k":"v"}'`, `--metadata @file.json`, `--metadata -` | inline, file, or stdin |

Relation flags take what positional args take: `stone thing provision --name Probe --location hq --type temp-sensor`. The key is looked up in the current organization, a code ignores case, and more than one match fails with the candidate ids. `-o json` output still shows relations as ids.

### Auth-collection ergonomics

`thing`, `nats-user`, and `nebula-host` are PocketBase auth collections. The CLI smooths over two PB requirements so callers don't have to think about them:

- When a non-empty `password` is sent on create or update, `passwordConfirm` is mirrored to match, and `emailVisibility` defaults to `true` if unset. This applies to typed CRUD, `apply`, and `edit`.
- On `create`, pass `--random-password` instead of `--password` to have the CLI generate a 32-char URL-safe password (`crypto/rand`, base64). The generated value is printed once to **stderr** so stdout stays clean for parsers. `--password` and `--random-password` are mutually exclusive; exactly one is required.

```sh
stone thing create --email reader-01@things.example.com --code reader-01 \
    --type <thing_type_id> --random-password -o json
# stderr: generated password: <value>
# stdout: { ...record... }
```

**Codes (platform ADR 0003).** `--code` is optional on `thing create`,
`location create` and `thing provision`: leave it out and the server generates
one under the type's `--prefix`, like `CA-9KD-4PX`, returned with the record. A
code stencilled on the hardware (`DOOR-1`) is still the right one to pass. A
code is frozen once set, and so is a Thing's or Location's `--type`; a wrong
type is fixed by delete and recreate. Code uniqueness ignores case, so
`stone thing get ca-9kd-4px` finds `CA-9KD-4PX`.

### Provisioning a device (prefer this over `create` for real hardware)

```sh
stone thing provision --code gw-01 --name "Gateway 01"     --type gateway --nats-mode auto     --nebula-mode auto --nebula-network main --nebula-ip 10.128.0.42
```

Wraps `POST /api/org/things`: Thing + NATS identity + Nebula host in **one
server-side transaction**. Email and password are server-generated; the password
is printed **once** and is not retrievable afterwards, so capture it.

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

- `--nats-mode` / `--nebula-mode`: `none` (default), `auto`, or `link`.
- `auto` NATS uses the org's active account and its default role unless `--nats-role` is given.
- `auto` Nebula **requires** `--nebula-network` and `--nebula-ip` — the route does not allocate an address.
- `link` takes `--nats-user <id>` / `--nebula-host <id>`.
- Attaching either identity is owner/admin. Both modes at `none` is member-level.

`--reads-inventory` (platform v0.27.0+, owner/admin) lets a Thing read its whole organization's inventory through `GET /api/me/inventory`, which the history service uses. `provision` cannot set it: follow with `stone thing update <code> --reads-inventory`. It is a grant, not a label, so confirm before setting it.

Use plain `thing create` when the goal is an inventory record (and for anything
that will round-trip through `pull`/`apply`), `provision` when the goal is a
device that can connect.

### Joining an organization by invitation

```sh
stone invite accept <token>          # wraps POST /api/org/invites/accept
stone org switch <code|name|id>           # then set the active org, which also syncs NATS creds
```

The token is the `?token=` value from the invitation link, not the invite
record's id. The invitation is matched to the caller by email address, so this
only redeems one issued to them. `current_organization` is set only when it was
blank, which is why `org switch` is a separate step — and it is what writes the
nats-cli context the new membership has no creds for yet.

Responses worth distinguishing: `200` with `alreadyMember: true` is success (a
double-clicked link; the invitation is deleted either way), `403` means the
invitation was issued to a different address, `410` means it expired.

### Reading the activity feed

```sh
stone activity ls --limit 20                        # newest first, no --sort needed
stone activity ls --filter 'resource_id="<id>"'     # everything done to one record
stone activity ls --filter 'action="deleted"' -o json
```

Org-scoped and readable by every role. It covers the five collections whose
reads are org-scoped with no role branch — things, locations and the three type
collections — and records no field values, only actor, action, record and
labels. It is not `audit_logs`, which is operator-only and carries full
snapshots.

## Declarative workflow

```sh
stone pull                                  # writes <workspace>/<collection>/<lookup-key>.yaml per record
stone apply                                 # 50-record batches; falls back to one at a time, so not all-or-nothing
stone apply path/to/dir path/to/file.yaml   # restrict to specific paths
stone apply --dry-run                       # print creates and changed fields; send nothing
stone apply --dry-run --exit-code           # exit 2 if anything would be sent, 0 if in sync (CI drift check)
```

Properties:

- **Idempotent.** Records with an `id` are PATCHed with only the fields that differ from the server; unchanged records are not sent. Records without an `id` are POSTed and the returned id is written back into the file (a failed write-back is reported as a failure).
- **An unknown outcome is not retried.** If a batch of creates fails without PocketBase answering (timeout, dropped connection, proxy error), `apply` does not re-send it, because it may have committed. It lists the files; check `stone <collection> ls` and add the ids of any that exist before re-running.
- **One organization per workspace.** A record whose `organization` is not the current one stops apply before anything is sent; `--any-org` overrides. Files in a directory that is not a collection are skipped with a `skip` line on stderr.
- **Friendly filenames.** Files are named by the entity's lookup key, falling back to `name`, then id. Filename collisions get a `-<id>` suffix, and pulls are sorted by id so the suffix lands on the same record across runs. Filenames are cosmetic — `apply` keys on the `id` field inside each file.
- **No deletes.** Records present on the server but absent locally are left alone. For deletion, use `stone <type> delete <id|key>` or the web UI.
- **Org-scoped auto-fill.** On create, the current organization is injected into org-scoped records that don't already have one.
- **Server-managed fields ignored.** `collectionId`, `collectionName` and `created` are stripped on pull and ignored on apply. `updated` is kept, and never sent.
- **Stale files are refused.** `updated` in a file is the record's time at the last pull or apply. If the server's record has changed since, and the file has something to send, apply refuses and sends nothing — the file's other fields would overwrite the newer values. Commit, `stone pull`, restore your edits from `git diff`, apply again; or `--force` to overwrite. Files without `updated` are not checked. Apply writes the new `updated` (and a new record's id) back into each file it writes, which drops comments in that file.
- **Credentials are never written out.** `pull` drops `nats_users.creds_file` (the credential itself), `nebula_hosts.config_yaml` (the host private key, inline), `invites.token`, and the server-generated certificates, JWTs and action triggers beside them, printing what it left out per collection. It also drops every `active` flag the platform acts on (`things`, `nats_users`, `nebula_hosts`, `nats_accounts`, `organizations`): a stale `active: true` applied back would reactivate a device or lift a suspension. Pull-side only: a hand-written `revoke: true` or `active: false` still applies. See `workspaceOmit` in `cmd/sync.go`.
- **Read-only entities are excluded.** `activity` is append-only on the platform, so it is neither pulled nor applied.
- **Only what the caller can apply back.** `organizations`, `nats_accounts` and `nebula_ca` have operator-only update rules, so `pull` skips them (and says so on stderr) unless the user has `is_operator` or is a superuser. Memberships are filtered to the current organization, because the platform also lists the user's own memberships in other organizations. A workspace pulled as owner/admin by an older CLI may still hold those files; `apply` fails on each with a 404 until they are deleted.

Put the workspace under git for diff, history, and review.

## NATS and JetStream

```sh
stone nats pub <subject> <payload>                    # payload may be literal, @file, or -
stone nats pub <subject> @msg.json --js               # JetStream publish, prints ack
stone nats sub <subject>                              # subscribe (Ctrl-C to stop)
stone nats req <subject> <payload> --timeout 5s

stone kv get <bucket> <key>
stone kv put <bucket> <key> <value>                   # value: literal, @file, or -
stone kv del <bucket> <key>
stone kv watch <bucket>
stone kv ls <bucket>                                  # list keys in <bucket>

stone kv bucket ls                                    # list all KV buckets
stone kv bucket info <name>
stone kv bucket create <name> --history 5 --ttl 720h
stone kv bucket delete <name>

stone js stream ls
stone js stream info <name>
stone js stream create <name> --subject 'foo.>' --max-age 24h --storage file
stone js stream create <name> --config stream.yaml    # advanced
stone js stream purge <name>
stone js stream delete <name>
stone js pull                     # stream + bucket config -> <workspace>/jetstream/{streams,kv}/
stone js apply [--dry-run]        # create/update from those files; refuses ones changed on the server since pull (--force)
stone js pull --domain <thing>    # an edge leaf node's JetStream (domain = thing code) -> jetstream/domains/<code>/{streams,kv}/
stone js apply --domain <thing>   # apply jetstream/domains/<code>/ to that leaf; a file of another domain stops apply

stone nats sync-context                               # re-issue per-org creds after rotation
```

`--domain` reaches a leaf through the hub. The hub forwards only what the leaf's uplink credential (the thing's NATS user) may subscribe to, so its NATS role needs `$JS.<code>.API.>` or `$JS.*.API.>` on subscribe. The demo `gateway` role has it from platform v0.20.1; a hand-written role may not, and the command then fails with "no responders" and names this cause.

`stone nats sync-context` is the rotation hook: re-run after `stone nats-user update <id> --regenerate` or `--revoke`, or any time the linked `nats_users` record's `creds_file` changes.

To share a `token_req` export with other accounts, list their public keys: `stone nats-export update <name> --allowed-importers '["A..."]'`. pb-nats signs the activation token for each listed account that imports it, so nobody pastes one. Removing a key revokes it; pb-nats records the cutoff in `revocations`, which `pull` does not write. Needs pb-nats v0.3.3+.

## Per-org NATS creds

When `nats_url` is set on the stone context, `stone org switch <org>`:

1. Looks up the calling user's `memberships` record for `<org>`.
2. Reads the linked `nats_users` record and its `creds_file`.
3. Writes `<config>/stone/creds/stone-<ctx>-<org>.creds` (`<config>` is `xdg.ConfigHome`: `~/.config` on Linux, `~/Library/Application Support` on macOS, `%LOCALAPPDATA%` on Windows) and `~/.config/nats/context/stone-<ctx>-<org>.json` (on every OS — where nats-cli reads it). `<org>` is the sanitized organization **name**.
4. Updates the stone context's `nats_context` to that name.

Pass `--set-nats-default` to also point the user's `nats` CLI default at it. Pass `--no-nats` to skip the sync. Pass `--verbose` to either `org switch` or `nats sync-context` to print user/membership/NATS user ids on stderr.

The `nats-sync: skipped` line is informational, not an error:

| Reason | Meaning |
|---|---|
| `no NATS URL on this stone context` | `nats_url` was never set; re-create the context or pass `--nats-url` to a future `org switch` |
| `no membership found for this user+org` | acting as an operator on an org you aren't a member of; creds are per-membership |
| `membership has no linked nats_user` | platform hasn't provisioned a NATS user for this membership yet |
| `(--no-nats)` | the flag was passed |

## Credential lifecycle — five distinct operations

Do not substitute one of these for another. They differ in blast radius.

| Intent | Command | Effect |
|---|---|---|
| Re-sign my own credential | `stone nats creds rotate` | Same key, fresh JWT for the caller's own identity. Any role, incl. dashboard. No id — derived from the token. Refused (403) while suspended. |
| Re-sign someone else's | `stone nats-user update <username> --regenerate` | Same key, fresh JWT. Owner/admin. |
| Replace a leaked credential | `stone nats-user update <username> --revoke` | New key pair; the old key goes on the account's revocation list, so NATS rejects every old copy **immediately and permanently**; a working replacement is issued and the identity **stays active**. Owner/admin. |
| Suspend / reactivate an identity | `stone nats-user update <username> --active=false` / `--active=true` | Suspend revokes the key and issues nothing back; reactivate issues a fresh credential. Owner/admin. |
| Decommission the device | `stone thing update <code> --active=false` | Signs the device out, blocks re-login, suspends its linked NATS identity **and** blocklists its linked Nebula host (on config redeploy). Owner/admin. |

Rules a caller must not get wrong:

- **Rotation is not revocation.** `rotate` and `--regenerate` re-sign for the same key, so the previous credential stays valid until it expires. After a suspected compromise use `--revoke`.
- **`--revoke` is not a suspend.** It hands back a working replacement and leaves the identity active — the leaked file dies, the identity does not. To take an identity out of service, use `--active=false` on the `nats-user` (or, for a device, on its `thing`).
- **`active` on a `nats-user` is never written by `pull`.** pb-nats acts on its change, so a stale workspace value re-applied would suspend or un-suspend someone. A hand-written `active: false` still applies.
- **`--active=false` on a thing is destructive to device operation, not a label.** Reactivating issues a *fresh* NATS credential; the previous `.creds` file stays revoked forever and must be replaced on the device. Confirm intent before running it.
- **`pull` never writes `active` on a thing either**, but `apply` sends one written by hand. `active: false` in a workspace file decommissions real hardware on the next apply.
- **A deactivated Thing's identities stay down until the Thing comes back.** The platform refuses `--active=true`, `--regenerate` and `--revoke` on its NATS identity, and `--active=true` and `--renew` on its Nebula host, with a 400 naming the Thing. Reactivate the Thing instead.
- Re-run `stone nats sync-context` after any operation that changes the caller's own credential.

NATS roles (platform v0.10.0 and v0.11.0):

- **An empty permission list grants nothing.** A direction that neither the role nor the user allows is signed as a deny of everything. For full access write `[">"]`. A role that sends requests needs `_INBOX.>` on subscribe, unless it already has `>`.
- **A limit of 0 is refused** on a role's `max_subscriptions`, `max_data` and `max_payload`, and on an account's four connection limits. Leave a role limit out, or pass `-1`: no per-user limit, and the account limit still applies. A workspace pulled before v0.11.0 can hold `0` limits; `apply` fails on them until they are re-pulled or set to `-1`.

Org account signing keys (owner/admin, active org, no record id):

```sh
stone nats account-keys add-signing              # routine; existing user JWTs stay valid
stone nats account-keys remove-signing <pubkey>  # last remaining key cannot be removed
stone nats account-keys rotate                   # EMERGENCY: invalidates every user JWT in the account
```

## Nebula overlay — two operations that are not record writes

The records are ordinary entities (`nebula-ca`, `nebula-network`, `nebula-host`).
CA rotation lives under `stone nebula` because a PocketBase rule cannot express it.

```sh
stone nebula ca-rotate prepare|commit|finish
```

Rules a caller must not get wrong:

- **`ca-rotate` is three steps with a wait between them, and the wait is the feature.** Nebula verification is mutual — each peer checks the other against its *own* local CA pool, with no chain and no fallback — and hosts pull their config on their own schedule. `prepare` publishes trust in the incoming CA and moves no issuance, so it is fully reversible. Only once **every** host has fetched its config does `commit` become safe; it switches issuance and re-signs every active host, with both CAs trusted throughout. `finish` drops the outgoing CA. Never run the three back to back — that is the single write the three-step design exists to avoid, and it splits the mesh for as long as propagation takes.
- **`finish` is interlocked and the refusal is informative.** It is refused while any active host still holds a certificate from the outgoing CA, and the error names the host. Deploy that host's config and retry; do not look for a force flag, there isn't one.
- **A CA cannot be renewed, only rotated.** Check `stone nebula-ca ls` for the expiry and start months ahead, not weeks — the wait in the middle cannot be compressed.
- **A network's `cidr_range` cannot change once the network exists.** Host certificates carry it, so the platform refuses the update. Create a new network instead.
- **Re-issue a host certificate one host at a time**, with `stone nebula-host update <hostname> --renew`, redeploying each config as you go. Do not script a sweep: re-signing moves a certificate's fingerprint, and a fingerprint is what the revocation blocklist matches, so a bulk re-issue rewrites every peer config in the mesh.
- **`--active=false` on a `nebula-host` is revocation**, and it now reaches every network under the same CA rather than just the host's own — Nebula's trust boundary is the CA. It takes effect when each *peer's* config is redeployed, not instantly. Deactivate to revoke; deleting the record leaves the certificate trusted until it expires, because a fingerprint that is not in the database cannot be blocklisted.
- **`--renew` is refused on an inactive host** (pb-nebula v0.3.3). The blocklist is built from the stored certificate, so re-issuing would un-revoke the one the device still holds. Reactivating re-issues anyway.
- **`--is-relay` needs `--public-host-port`.** Without it the host listens on an ephemeral port while every peer is handed its overlay IP as a usable path.
- **`--unsafe-networks` and `--unsafe-routes` are two halves on two different hosts.** The first is signed into the *gateway's* certificate and authorizes it to route that subnet; the second goes on every host that wants to reach it, with `via` set to the gateway's overlay IP. Neither derives the other, and setting only one moves no traffic.
- **Three JSON flags describe a host's underlay addresses** (pb-nebula v0.4.0+). `--additional-host-ports '["[2001:db8::1]:4242"]'` adds addresses peers dial beyond `--public-host-port` (max 8, port 0 refused). `--advertise-addrs '["203.0.113.5:0"]'` adds addresses this host reports, for example behind 1:1 NAT (port 0 = its listening port). `--local-allow-list '{"interfaces":{"docker.*":false}}'` filters which of its own addresses it reports, in Nebula's format. Nebula refuses to start on an `advertise_addrs` entry it cannot parse or resolve, so check the value before you redeploy an unattended host.

Requires a platform on **pb-nebula v0.3.0+**. Against v0.2.0 the routes 404 and the newer host flags name fields the collection lacks, so the write is discarded and the command still reports success.

## Known limitations

- `apply` does not delete server records absent from the workspace.
- No JetStream **consumer** management (use `nats` CLI).
- `nats-account` and `nebula-ca` are **operator-only for every field** — both `updateRule`s admit no tenant role, so an owner/admin PATCH of any field on either returns 404. The tenant operations live behind routes: `stone nats account-keys` and `stone nebula ca-rotate`.
- File fields have no CLI upload path: `locations.floorplan`, `things.photo`, `locations.photo`, `organizations.logo`. Use the console.

## Configuration files

```
$XDG_CONFIG_HOME/stone/
├── config.yaml                       # active_context, output default
├── contexts/
│   └── <name>/context.yaml           # url, auth (token, email, user_id), current_organization, nats_url, nats_context, workspace
└── creds/
    └── stone-<ctx>-<org>.creds       # per-org NATS creds (written by org switch)

$XDG_CONFIG_HOME/nats/context/
└── stone-<ctx>-<org>.json            # matching nats-cli context (written by org switch)
```

Permissions on the context and creds files are 0600.
