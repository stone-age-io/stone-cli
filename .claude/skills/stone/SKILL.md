---
name: stone
description: Use when the user wants to interact with the Stone Age IoT Platform via the `stone` CLI — managing tenant resources (things, locations, thing-types, memberships, NATS users/roles, Nebula hosts), applying declarative YAML workspaces (pull/apply GitOps), publishing/subscribing on the platform's NATS, or reading/writing JetStream KV. Triggers on commands starting with `stone`, requests like "create a thing", "switch org", "pull the workspace", "publish to NATS on the platform".
---

# stone CLI skill

`stone` is the official CLI for the Stone Age IoT Platform. It talks to a PocketBase server for tenant data and to NATS/JetStream for messaging. This skill teaches you when to use it and how to chain its commands safely.

## Bootstrap — run before any real work

Before invoking entity, NATS, or pull/apply commands, verify the CLI's per-user state. Walk this chain top-to-bottom and stop at the first step that's already satisfied.

State lives under the OS config directory (`$XDG_CONFIG_HOME/stone/` if set, else `~/.config/stone/` on Linux, `~/Library/Application Support/stone/` on macOS, `%LOCALAPPDATA%\stone\` on Windows). It is **per OS user**, not per repo. If a context already exists from an earlier session, reuse it — don't recreate.

1. **Context exists?**
   ```sh
   stone context ls
   ```
   - If empty, you need a server URL from the user. Ask, then:
     ```sh
     stone context create <name> --url <https://pb.example.com> [--nats-url nats://host:4222]
     ```
   - Always include `--nats-url` if the user mentioned NATS, JetStream, KV, or per-org creds. Without it, NATS sync silently skips on `org switch`.

2. **Authenticated?**
   ```sh
   stone auth whoami
   ```
   - Read the `session:` line, not just the exit status. `whoami` reads local state and succeeds whether or not the token still works; `session: EXPIRED …` means every subsequent command fails until the user logs in again.
   - On failure or expiry: `stone auth login` is interactive (prompts for email + password). You cannot supply these. Surface the requirement and let the user run it themselves, or have them pass `--email`/`--password` flags if they prefer.

3. **Current organization set?**
   ```sh
   stone org current
   ```
   - If empty and the user's task touches a collection the CLI auto-filters by org (`OrgScoped: true` in `cmd/entity.go` — everything except `organization` and `membership`), pick one. (`membership` carries an org relation but is intentionally not auto-filtered so users see memberships across every org; `organization` access is gated server-side by `is_operator`.)
     ```sh
     stone org ls
     stone org switch <code>          # also writes per-org NATS creds when nats_url is set
     ```
   - `org switch` always switches the org server-side. If it prints `nats-sync: skipped — <reason>`, that's expected when `nats_url` isn't set or the user has no NATS user provisioned; don't treat it as failure unless the user actually needs NATS.

4. **Workspace set?** (only for `pull`/`apply`)
   ```sh
   stone pull --workspace . --set-workspace   # from an empty dir, ideally under git
   ```

## Output discipline

Always pass `--output json` (or `-o json`) when you intend to parse the result. Default table output is for humans and is not stable. Examples:

```sh
stone thing get sensor-42 --fields id -o json      # single record by code; projected server-side
stone thing ls -o json | jq '.[].id'               # all ids
```

The persistent flags `--context <name>` (override active context) and `--debug` (log HTTP to stderr) work on every command — use `--debug` when troubleshooting.

## Entity model — typed CRUD

Verbs `ls / get / create / update / delete / edit` are synthesized from a single `EntitySpec` table in `cmd/entity.go`. Naming is flexible: `stone thing`, `stone things`, `stone thing_type`, `stone thing-types` all resolve.

| Entity | Org-scoped | Verbs |
|---|---|---|
| `thing`, `location`, `location-type`, `thing-type`, `thing-type-operation` | yes | full |
| `invite` | yes | full |
| `nats-user`, `nats-role`, `nats-import`, `nats-export` | yes | full |
| `nebula-network`, `nebula-host` | yes | full |
| `nats-account`, `nebula-ca` | yes | `ls / get / update / edit` only (and every field is operator-only in practice — see Nebula overlay / `stone nats account-keys`) |
| `membership` | no (org relation present, but not auto-filtered) | full |
| `organization` | no (gated server-side by `is_operator`) | full |
| `activity` | yes | `ls / get` only — append-only on the platform; not pulled or applied |

### Positional record args: id or natural key

`get`, `update`, `delete`, and `edit` accept either a 15-char PocketBase id or the entity's lookup key — exact match, scoped to the current org. Zero or multiple matches fail (ambiguity lists the candidate ids; fall back to the id then). Prefer keys for one-off operations; you usually don't need an `ls`+`jq` round trip first.

| Entities | Lookup key |
|---|---|
| `thing`, `location`, `location-type`, `thing-type` | `code` |
| `nebula-host` | `hostname` |
| `nats-user` | `nats_username` |
| `invite` | `email` |
| `membership` | — id only |
| `organization` | `code`, then `name` (both unique; the code wins a collision) |
| everything else | `name` |

`get` (alias `show`) prints one record. `--fields a,b,c` projects server-side on both `get` and `ls`; on `ls` table output the requested fields become the columns.

```sh
stone thing get sensor-42 -o json
stone nebula-host get edge-west --fields hostname,overlay_ip
stone thing ls --fields code,name -o json
```

### Relation columns are codes when a human reads, ids when you parse

`ls` tables and `get`'s key/value output print a relation as the target's
natural key (`type` → `temp-sensor`, `location` → `hq`, `user` →
`someone@example.com`). `-o json` and `-o yaml` are untouched and return the
relation id the server sent.

**This matters for you specifically:** a code you read off a table works in a
relation flag (`--type temp-sensor`), but to parse output, use `-o json`, never
a table.

A blank relation cell means unset *or* not readable by this caller — `-o json`
distinguishes them.

### Field flag rules

- **Relations** (`--type`, `--location`, `--role-id`, `--network-id`, etc.) take the target's natural key or a 15-char id, resolved exactly like a positional arg (current org, a code ignores case, ambiguity fails with the candidate ids). Since stone 0.9.0. The relations to users (`--owner`, `--user`, `--invited-by`) are id-only.
- **Multi-relations** (`--operations heartbeat,reboot` or repeated `--operations heartbeat --operations reboot`) accept comma-separated lists, each value resolved the same way.
- **JSON fields** (`--metadata`, `--metadata-schema`, `--firewall-inbound`, …) accept:
  - inline JSON: `--metadata '{"k":"v"}'`
  - file: `--metadata @./meta.json`
  - stdin: `--metadata -`
- **Selects/multiselects** (e.g. `--capability publish`) are validated against a whitelist; the CLI prints the choices in `--help`.

### Auth collections (`thing`, `nats-user`, `nebula-host`)

These collections are PocketBase auth records. The CLI handles two PB quirks for you:

- `passwordConfirm` is mirrored from `password` automatically; never pass it yourself.
- `emailVisibility` defaults to `true` on create when a password is supplied.

On `create` you must pass exactly one of:
- `--password '<value>'` — explicit password (min 8 chars).
- `--random-password` — CLI generates a 32-char URL-safe password and prints it **to stderr** (stdout stays clean for parsers). Prefer this for non-interactive flows where you'll capture stderr.

### Examples

```sh
stone location create --name "HQ" --code hq -o json
stone thing-type create --name "Temp Sensor" --code temp \
    --subject-prefix telemetry.sensors -o json

# Explicit password
stone thing create --email s42@example.com --password 'changeMe123!' \
    --code sensor-42 --type temp-sensor --location hq -o json

# CLI-generated password (printed once to stderr)
stone thing create --email s43@example.com --random-password \
    --code sensor-43 --type temp-sensor -o json 2> pw.txt

stone thing get sensor-42 --fields code,name,location   # lookup by code (case ignored) or id
stone thing edit sensor-42         # opens $EDITOR with YAML, PATCHes on save
```

### Codes

- `--code` is optional on `thing create`, `location create` and `thing provision`. Omitted, the server generates one under the type's prefix (`CA-9KD-4PX`); read it back from `-o json`.
- Set a type's prefix with `--prefix` (1-4 capitals) on `thing-type` / `location-type`. Thing and Location prefixes must differ; the server refuses a clash.
- A code is frozen once set. A Thing's or Location's `--type` is too: an update that changes it returns 404. Fix a wrong type by delete and recreate.
- Code lookups ignore case; everything else is exact.

### Provisioning a device

`stone thing create` writes an inventory row only. To stand up real hardware, use the transactional route:

```sh
stone thing provision --code gw-01 --name "Gateway 01"   --type gateway --location hq --nats-mode auto   --nebula-mode auto --nebula-network main --nebula-ip 10.128.0.42
```

- Wraps `POST /api/org/things`: Thing + NATS identity + Nebula host in one transaction. No partial state on failure.
- `--nats-mode` / `--nebula-mode` are `none` (default) | `auto` | `link`.
- `auto` Nebula requires `--nebula-network` **and** `--nebula-ip`; no address is allocated for you.
- Email and password are server-generated. **The password prints once** — capture it in the same step or it is gone.
- Attaching either identity requires owner/admin.
- `provision` cannot grant `--reads-inventory` (platform v0.27.0+): a Thing that must read the organization's inventory through `GET /api/me/inventory` (the history service) needs `stone thing update <code> --reads-inventory` afterwards. Owner/admin; without it the route answers 403.

### Accepting an invitation

```sh
stone invite accept <token>     # wraps POST /api/org/invites/accept
stone org switch <code|name|id>      # separate step; also syncs the new membership's NATS creds
```

The token is the `?token=` value from the invitation link, **not** the invite record's id. Matched to the caller by email address, so it only redeems an invitation issued to them. `current_organization` is set only when it was blank — that is why `org switch` follows. `200` with `alreadyMember: true` is success, `403` means a different address, `410` means expired.

### Reading the activity feed

```sh
stone activity ls --limit 20                       # newest first; no --sort needed
stone activity ls --filter 'resource_id="<id>"'    # everything done to one record
```

Org-scoped, every role can read it, and it records no field values — actor, action, record and labels only. Covers things, locations and the three type collections. It is not `audit_logs`, which is operator-only.

## Pull / apply (GitOps workflow)

Use when the user wants to manage many records declaratively, version them in git, or apply changes from a YAML directory.

```sh
stone pull                    # writes <workspace>/<collection>/<lookup-key>.yaml
stone apply                   # walks workspace, batches up to 50/request via /api/batch
stone apply path/to/file.yaml # apply specific files only
stone apply --dry-run         # show creates and changed fields; send nothing
```

Important semantics:
- Records with an `id` field are PATCHed with only the fields that differ from the server; unchanged records are not sent. Records without are POSTed, and the server-assigned id is **written back into the file**.
- Run `stone apply --dry-run` first when the user hasn't seen what will change.
- A record whose `organization` is not the current org stops apply before anything is sent. Switch org or use a workspace per org; `--any-org` only if the user means it. A `skip <path>` line means the file's directory is not a collection name.
- `apply` is idempotent — safe to re-run. **Except** after `failed   batch of N <collection> creates: ... the server may have created them anyway`: the connection failed mid-batch, so those records may exist without ids in their files. Run `stone <collection> ls`, add the id of each one that exists to its file, and only then re-run, or it is created twice.
- `apply` **does not delete** records that exist on the server but are absent locally. Use `stone <type> delete <id|key>` for that. A whole-workspace apply lists them as `no file  <collection>/<key> [<id>]`; `stone pull` brings them into the workspace.
- `--dry-run --exit-code` (on `apply` and `js apply`) exits 2 when something would be sent, 0 when in sync, 1 on error. Use it for drift checks; `no file` records don't count.
- Org-scoped records get `organization` auto-injected on create if missing — relies on the current org being set.
- Server-managed fields (`collectionId`, `collectionName`, `created`) are stripped by `pull` and ignored by `apply`. `updated` is kept as a lock: don't edit or remove it.
- **`N file(s) are older than the record on the server; nothing was sent`** means someone changed those records after the pull. Do **not** reach for `--force` on your own — it overwrites their change. Have the user commit, `stone pull`, then re-make their edits from `git diff` and apply again. Use `--force` only if the user says to overwrite.
- `pull` does **not** write credentials or server-generated material into the workspace: `nats_users.creds_file` (the credential itself), `nebula_hosts.config_yaml` (host private key, inline), `invites.token`, plus certificates, JWTs and action triggers. It prints what it omitted per collection. This is pull-side only — a hand-written `revoke: true` still applies.
- Read-only entities (`activity`) are excluded from both.
- `pull` skips `organizations`, `nats_accounts` and `nebula_ca` unless the user is a Platform Operator (`is_operator`) or a superuser: their update rules are operator-only, so `apply` could not write them back. Memberships are filtered to the current organization. If an older workspace still holds those files, `apply` 404s on each; delete them.
- Filenames are the entity's lookup key, falling back to `name`, then id, with a `-<id>` suffix on collisions. They are cosmetic — `apply` identifies records solely by the `id` field inside each file, so renaming files is safe.

## NATS / JetStream

`stone` reuses the user's nats-cli contexts. After `org switch` (with `nats_url` configured), a per-org context named `stone-<ctx>-<org>` is written and selected.

```sh
stone nats pub demo.hello 'world'
stone nats pub events.x @./payload.json --js   # JetStream publish; prints ack
stone nats sub 'demo.>'
stone nats req svc.echo 'ping' --timeout 5s

stone kv get twins device.42
stone kv put twins device.42 '{"online":true}'
stone kv put twins device.42 @./twin.json
stone kv ls twins                              # list keys in the bucket
stone kv watch twins

stone kv bucket ls                             # list all KV buckets
stone kv bucket info twins
stone kv bucket create twins --history 5 --ttl 720h
stone kv bucket delete twins

stone js stream ls
stone js stream view twins --last 20          # most recent N messages (newest first)
stone js stream create twins --subject 'twins.>' --max-age 24h --storage file

stone js pull                  # stream + KV bucket config → <workspace>/jetstream/{streams,kv}/
stone js apply --dry-run       # diff the files against the server
stone js apply                 # create/update; refuses files the server changed since pull (--force)
stone js pull --domain SITE-01 # an edge leaf's JetStream → jetstream/domains/SITE-01/{streams,kv}/
stone js apply --domain SITE-01

stone nats sync-context        # re-issue per-org creds after key rotation
```

`stone` does **not** manage JetStream consumers — use the `nats` CLI for that.

`js pull`/`js apply` are separate from `pull`/`apply` (which skips `jetstream/`).
A stream file is the whole config, so a key deleted from it goes back to the
server default on apply. A KV bucket's file is in bucket form (`history`,
`ttl`); never edit its `KV_` stream as a stream. They handle config only; for
stream data use `nats --context stone-<ctx>-<org> stream backup <stream> <dir>`.

`--domain <thing>` targets an edge site's leaf node. Its JetStream domain is
the thing's code, and the flag takes the code or the id. Without the flag,
pull and apply use the hub, and apply steps over `jetstream/domains/`. Apply
refuses a file whose domain does not match the connection. If the command
says "no responders", either the leaf is offline or its uplink NATS role (the
thing's own) does not allow subscribe on `$JS.<code>.API.>`. Tell the user to
add `$JS.*.API.>` to that role's subscribe list. Do not retry. A connected
leaf keeps its old permissions until the edge site re-fetches its leaf config
and reconnects, so the error persists until then.

## Nebula overlay

Records are ordinary entities. CA rotation is a route, under `stone nebula`:

```sh
stone nebula ca-rotate prepare|commit|finish   # roll the org's CA, one step at a time
```

- **Never run the three rotation steps back to back.** Nebula verification is mutual and hosts pull their config on their own schedule, so `commit` is only safe once *every* host has fetched what `prepare` published. Running them together is the single write the three-step design exists to avoid, and it splits the mesh until propagation catches up. `prepare` is reversible; `commit` re-signs every active host; `finish` drops the outgoing CA and is refused (by name) while any active host still holds one.
- **A network's `cidr_range` cannot change once it exists** (host certificates carry it); the platform refuses the update. Create a new network instead.
- **Re-issue host certificates one at a time** with `stone nebula-host update <hostname> --renew`, redeploying each config; never script a sweep, because re-signing moves a fingerprint and the revocation blocklist matches on fingerprints.
- **`--active=false` on a `nebula-host` revokes it across the whole CA**, not just its own network, and takes effect when each *peer's* config is redeployed. Deactivate to revoke — deleting the record leaves the certificate trusted until expiry. `--renew` is refused on an inactive host; reactivating re-issues anyway.
- **`--is-relay` requires `--public-host-port`.** `--unsafe-networks` (on the gateway, signed into its certificate) and `--unsafe-routes` (on each consumer, `via` the gateway's overlay IP) are two halves on two different hosts; setting one alone moves no traffic.
- **Underlay address flags are JSON** (pb-nebula v0.4.0+): `--additional-host-ports` (more host:port addresses peers dial), `--advertise-addrs` (more addresses this host reports; port 0 = its listening port) and `--local-allow-list` (Nebula's allow-list object). A bad `advertise_addrs` entry stops Nebula at its next start.

## Common failure modes and how to react

- **`not authenticated. run: stone auth login`** — no token on the context. Surface to user; they run `stone auth login`.
- **`the session for this context expired <date>`** — the token aged out. Same fix, and worth stating plainly: before the CLI checked this, an expired session came back as **empty lists with exit status 0**, because PocketBase serves a token it will not accept as a guest rather than refusing it. If a `ls` ever looks suspiciously empty on an older build, check `stone auth whoami` before concluding the org is empty.
- **`no active context`** — bootstrap step 1 was skipped.
- **`collection is org-scoped but no current organization set`** — bootstrap step 3.
- **`nats-sync: skipped — no NATS URL on this stone context`** — `nats_url` was never set. If the user actually needs NATS, run `stone context create` again or `stone org switch <org> --nats-url nats://...` to set it.
- **`nats-sync: skipped — no membership found for this user+org`** — the authenticated user is an operator on an org they aren't a member of; NATS creds are per-membership. Not a bug.
- **`--<flag>: no <entity> with <key> "..."`** — the relation flag's key matched nothing in this org. Check it with `stone <type> ls`.
- **HTTP 400 from PocketBase on a relation field** — an id-only relation to users (`--owner`, `--user`, `--invited-by`) got something that isn't a 15-char id.
- **`multiple <plural> match <key> "..."`** — the natural key is ambiguous in this org. Use one of the 15-char ids listed in the error.
- **`Invalid CA rotation: ...`** — the rotation steps were run out of order, or `finish` was attempted while a host named in the message still holds an outgoing-CA certificate. Read the message; it says which. There is no force flag.
- **HTTP 404 updating `nebula-ca` or `nats-account`** — both are operator-only for every field. The tenant operations are `stone nebula ca-rotate` and `stone nats account-keys`.
- **`This NATS identity belongs to Thing <name>, which is deactivated`** (or `This Nebula host ...`) — `--active=true`, `--regenerate`, `--revoke` and `--renew` are refused on a deactivated Thing's identities. Reactivate the Thing (`stone thing update <code> --active=true`); do not look for a way round it.
- **HTTP 400 naming a limit and what 0 would do** — a NATS role or account limit of 0 is refused. Use `-1` (on a role: no per-user limit, the account's applies). On `stone apply`, the workspace was likely pulled before platform v0.11.0: re-pull, or set those limits to `-1`.
- **A NATS user can connect but publish or subscribe to nothing** — since pb-nats v0.3.0 an empty permission list grants nothing. Check the role's lists: `[">"]` is everything, and a role that sends requests needs `_INBOX.>` on subscribe.

## Things not to do

- Don't invent record ids. Pass a natural key you have seen, or look the id up first.
- Don't write a per-entity command — there isn't one. Everything routes through `entity.go`'s `EntitySpec` table.
- Don't run `stone apply` against a workspace you didn't `pull` from or hand-author with knowledge of the schema — apply will dutifully create records.
- Don't expect `apply` to delete things. It only creates and updates.
- Don't bypass `stone org switch` by editing `context.yaml` directly — you'll skip the per-org NATS creds sync.
- Don't script a `--renew` sweep across every host. Each re-issue moves a fingerprint and rewrites every peer's config; do them one at a time, redeploying as you go.
- Don't look for a `--rotate` flag on `nebula-ca`. The field exists but the collection's update rule is operator-only, so a tenant PATCH 404s; `stone nebula ca-rotate` is the way in.
