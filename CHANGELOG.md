# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html) from 1.0.0. Before
that, a minor version could break something.

History before `0.1.0` is not reconstructed here; `git log` is the record for
that period, and this file starts where the versioned releases do.

## [Unreleased]

**There is nothing to do.** `stone` works as in v0.16.0.

### Changed

- **From 1.0, what your scripts depend on stays stable.** [Stability](https://github.com/stone-age-io/platform-docs/blob/main/docs/stability.md) lists
  the surfaces. A minor or patch release only adds to them, and only a major
  release removes or changes one. A security fix is the one exception. The
  `table` output is for people and can change: scripts read `-o json`.

## [0.16.0] - 2026-12-31

### Changed

- **`nats-user create` and `nebula-host create` no longer need `--email` and
  `--password`.** Nothing signs in as either one. This needs platform v0.39.0;
  an older platform still asks for both.

### Fixed

- **`stone nats sync-context` says what to do when you have no NATS identity.**
  It blamed the platform's hooks, which never create one: you choose it in the
  console, under Settings.

## [0.15.1] - 2026-12-31

### Security

- **Built with Go 1.27.5.** Every release up to v0.15.0 was built with Go
  1.25.0, and so carried the standard library bugs fixed since, including in
  HTTP and JSON handling. The release now uses the same Go as the platform
  and the Agent. Building from source needs Go 1.27.5 too.
- `golang.org/x/crypto`, `golang.org/x/net` and `klauspost/compress` are
  updated. Their open advisories are in code `stone` does not contain.

## [0.15.0] - 2026-12-30

### Removed

- **`--active` on `nebula-network`.** Nothing ever acted on it, and platform
  v0.38.0 drops the field. If a workspace file under `nebula_networks/` has an
  `active:` line, delete it.

## [0.14.1] - 2026-12-20

**Exit codes a script can trust.** A mistyped subcommand under a group, such
as `stone js bucket info`, now fails with exit 1 instead of printing help and
exiting 0. Nothing changes for a command that already works.

### Fixed

- **An unknown subcommand under a group is an error.** `stone js bucket info
  twin` (the bucket commands are under `kv`) printed `js`'s help and exited 0,
  so a script took it for success. The platform's demo setup skipped creating
  a bucket because of it. Every command that only groups others now exits 1 on
  a word that names none of them, saying which word and suggesting a near one.
  A bare group, such as `stone js`, still prints its help and exits 0. The
  root command already refused an unknown word.

## [0.14.0] - 2026-12-19

**Inventory grants.** `stone thing update --reads-inventory` lets a Thing,
such as the history service, read its organization's inventory through the
platform's `GET /api/me/inventory`. Works with platform v0.27.0; against an
older one the flag writes nothing. Nothing changes for a command that already
works.

### Added

- **`stone thing create|update --reads-inventory`**, for platform v0.27.0's
  `things.reads_inventory`. It lets a Thing read its whole organization's
  inventory through `GET /api/me/inventory`, as the history service does.
  Owner/admin only; the platform refuses it from a member. `thing provision`
  cannot set it, because the route takes no such field: grant it with
  `thing update` afterwards. `pull` and `apply` carry it like any other field.
  Against a platform older than v0.27.0 the collection has no such field, so
  the write is discarded and the command still reports success.

### Changed

- The vendored platform schema moves from v0.22.0 to v0.27.0. Nothing else in
  it changed for the CLI.

### Fixed

- **The docs no longer say the demo `gateway` role lacks `$JS.*.API.>`.**
  The platform's demo seed has had it since v0.20.1, so `js pull --domain`
  reaches a demo leaf without a role change. A role written by hand, or a
  database seeded before v0.20.1, may still lack it.

### Upgrading

- **Platform v0.25.0 (nats-server 2.15.4) tightened subscribe permissions:**
  a `*` token no longer admits a subscription ending in `>`. A role set with
  `stone nats-role update --subscribe-permissions '["telemetry.*"]'` that a
  client used for `telemetry.>` is now refused at subscribe time; write the
  `>` it means.

## [0.13.0] - 2026-11-29

**Safer scripting.** `stone auth login --password-stdin` keeps the password
off the command line, and an unknown `-o` value is an error, not a table.
Works with platform v0.22.0. Nothing changes for a command that already
works.

### Added

- **`stone auth login --password-stdin`** reads the password from the first
  line of stdin, as `docker login --password-stdin` does, so a script does not
  put it on the command line where `ps` and shell history can see it. It needs
  `--email`, because the email prompt also reads stdin, and it refuses
  `--password` beside it.

### Fixed

- **An unknown output format is an error.** `-o jsno`, or a bad `output` key
  in the global config, printed a table and exited `0`, so a script that
  meant to ask for JSON parsed a table. Every command now refuses it with exit
  status `1` before it does anything. `table`, `json` and `yaml` are unchanged.

## [0.12.0] - 2026-11-22

**Templates.** `stone apply --template contract/` onboards the current
organization from an application's contract folder: its Thing Types,
operations and NATS roles. Works with platform v0.21.0. Nothing changes for
an existing workspace or for `apply` without the flag.

### Added

- **`stone apply --template <dir>`** applies one folder to the current
  organization, matching records by key (`code`, `name`) instead of id, so the
  same folder onboards every organization. Relations hold keys and are
  resolved in that organization; collections go in dependency order. Existing
  records get the fields that differ, missing ones are created, and nothing is
  written back or deleted. A template holds definitions only (Thing Types,
  operations, NATS roles, Location Types), and a file with `id`, `updated`,
  `created` or `organization` is refused. `--dry-run` and `--exit-code` work
  as for a workspace. Access control, kiosk, the helpdesk and services each
  ship a `contract/` folder in this form.

### Changed

- `nats-user --revoke` help says what it does on an identity with a
  device-held key.

## [0.11.0] - 2026-11-20

**Device-held keys.** `thing provision --nats-device-key --nebula-device-key`
provisions a device that keeps its own private keys; the platform holds only
the public halves. Needs platform v0.21.0. Nothing changes for existing
workspaces: `device_key` is now pulled, and reads `false` on every existing
identity.

### Added

- **Device-held keys.** `thing provision` takes `--nats-device-key` and
  `--nebula-device-key`, and optionally the device's public keys
  (`--nats-public-key`, `--nebula-public-key`, which takes `@host.pub`).
  `nats-user` and `nebula-host` gain `--device-key` and `--public-key` (the
  latter takes `@file`). The platform holds only the public half of such a
  key. `device_key` is pulled into a workspace; `public_key` is not, on
  either collection: it is device state, and the device enrolls its own key
  wherever the workspace is applied.
- The vendored platform schema is refreshed (platform v0.21.0).

### Changed

- **`stone nats sync-context` on a device-held key** says the key is held by
  the device, instead of advising `regenerate`, which cannot produce a
  credential the platform never had.

## [0.10.0] - 2026-11-18

**JetStream config in git.** `stone js pull` and `stone js apply` keep every
stream and KV bucket as a file in the workspace, beside the records `stone pull`
writes, and `--domain <thing>` does the same for an edge site's leaf node.
`--dry-run --exit-code` on both applies makes a CI drift check, and a
whole-workspace apply now lists what is on the server with no file. One visible
change: apply's summary line ends with a `no file N` count, so a script that
parses it should match a prefix. A YAML `--config` file now reads the keys the
server uses; before, most of them were ignored. Built against platform v0.20.1.
`--domain` needs the leaf's uplink role to allow `$JS.*.API.>`, which the
v0.20.1 demo seed's `gateway` role does.

### Added

- **`stone js pull` / `stone js apply`: JetStream config in git.** Pull writes
  every stream in the organization's account to
  `<workspace>/jetstream/streams/<stream>.yaml`, and every KV bucket, in bucket
  form, to `jetstream/kv/<bucket>.yaml`, with server defaults left out and
  durations as `24h`. Apply diffs each file against the server and creates or
  updates only what differs; `--dry-run` shows the changed fields. A
  `config_hash` in each file makes apply refuse a stream that changed or was
  deleted on the server since the pull (`--force` overrides). It also refuses a
  bucket whose stream has settings a bucket file cannot express, since an update
  would reset them, and a file of another organization (`--any-org`).
  Configuration only: no messages, no consumers, and nothing is ever deleted.
  `stone apply` now steps over the `jetstream/` directory.
- **`--exit-code` for drift checks.** `stone apply --dry-run --exit-code` and
  `stone js apply --dry-run --exit-code` exit 2 when apply would create or
  update something, 0 when the workspace and the server agree, and 1 on an
  error. That is enough for a scheduled CI job to catch someone changing a
  record in the console or running `nats stream edit`.
- **Apply lists what is on the server with no file.** Apply never deletes, so a
  record created in the console, or a stream made with `nats stream add`, was
  invisible to it. A whole-workspace `stone apply` or `stone js apply` now
  prints them as `no file` lines and counts them in its summary. It still leaves
  them alone. For `stone apply`, only collections the workspace has a directory
  for are checked.
- **`stone js pull --domain <thing>` / `stone js apply --domain <thing>`: an
  edge site's JetStream.** An edge leaf node's JetStream domain is its Thing's
  code, and `--domain` reaches it through the hub (`$JS.<code>.API.`). The
  flag takes the code or id and looks it up, so a typo fails fast instead of
  timing out. A leaf's files go to `jetstream/domains/<code>/streams|kv/` and
  record `domain: <code>`. Apply refuses a file whose domain is not the one it
  is connected to, whether the domain comes from the key or the directory.
  Without `--domain`, apply steps over `domains/`. **Requires** the leaf's
  uplink NATS role to allow subscribe on `$JS.<code>.API.>` (or
  `$JS.*.API.>`). The hub forwards only what that credential may subscribe
  to, and the demo seed's `gateway` role does not have it. Without it, the
  command fails and names that cause. A connected leaf picks up a role change
  only after the edge site re-fetches its leaf config and reconnects. Checked
  end to end against platform v0.20.0 and the demo seed's `GW-KC-01` leaf.
- **`js apply` accepts a pulled workspace with no files.** For example, an
  account with no streams on the hub and all of its config on leaves. A drift
  check on it exits 0 rather than failing with "no files found". `js pull`
  now creates `streams/` and `kv/` even when they would be empty. A
  workspace that was never pulled is still an error.

### Fixed

- **`js stream create --config` and `kv bucket create --config` read YAML
  properly.** A YAML file was decoded straight into nats.go's structs, which
  have only JSON tags, so `max_age`, `num_replicas` and every other two-word key
  were silently ignored, and `storage: memory` or `retention: workqueue` failed
  to parse at all. Both formats now use the keys the server and `nats` use,
  take durations as `24h` or nanoseconds, refuse an unknown key instead of
  dropping it, and accept a file `stone js pull` wrote.

## [0.9.0] - 2026-11-16

**Relation flags take natural keys.** `stone thing provision --location hq
--type gateway` works where it needed two ids looked up first. Nothing that
worked before changes: an id is still tried first, and `-o json` and `apply`
still deal in ids. Built against platform v0.20.0.

### Added

- **Relation flags take natural keys.** `--location hq`, `--type temp-sensor`,
  `--role-id operators`, `--operations heartbeat,reboot` and every other
  relation flag accept what a positional argument accepts: an id, or the
  target's natural key, looked up the same way (`resolveRecordID`: current
  organization, a code ignores case, more than one match is refused). An id
  still works and is tried first. This covers typed `create` and `update` and
  `thing provision`'s `--type`, `--location`, `--nats-user`, `--nats-role`,
  `--nebula-host` and `--nebula-network`. The relations to users (`--owner`,
  `--user`, `--invited-by`) stay id-only. Each key costs one lookup request;
  `-o json` output and `apply` are unchanged.
- A drift test checks each relation flag's target collection against the
  vendored platform schema.

## [0.8.0] - 2026-11-16

**`apply` checks before it writes.** It used to PATCH every field of every file
on every run. Now it compares each file with the server and sends only what
differs; it refuses a file whose record someone changed after your pull,
instead of quietly putting the old values back; and `--dry-run` shows what it
would do. It also stops creating records twice when a write-back or a batch
goes wrong. A minor version because `apply` now refuses things it used to
send: see **Upgrading**. Built against platform v0.20.0.

### Upgrading

- **Pull again** to turn on stale-file checking for an existing workspace.
  Files pulled by an earlier `stone` have no `updated` and are not checked.
  Commit first: pull overwrites your files.

### Added

- `stone apply` refuses files older than the record on the server. `pull` now
  keeps each record's `updated` time, and when a file has something to send
  but its `updated` is not the server's, someone changed the record after the
  pull: sending the file would put back the old value of every field it did
  not mean to change. Apply lists those files and sends nothing. `--force`
  sends them anyway. After each create or update, apply writes the new
  `updated` back into the file, which drops comments in it.
- `stone apply --dry-run` prints what would be created, and which fields of
  which records would be updated, without sending anything.
- `stone apply --any-org` (see Changed).

### Changed

- `apply` compares each update with the server and sends only the fields that
  differ, the way `edit` does. An unchanged record is not sent, so it no longer
  bumps `updated` or fires the platform's hooks on every run. (Stale values
  are caught by the `updated` check under Added.)
- `apply` refuses, before sending anything, a workspace holding records of an
  organization other than the current one. `pull` never clears a workspace, so
  a second organization pulled into the same directory was applied too. Pass
  `--any-org` to apply them anyway.
- `apply` prints a `skip` line for a file in a directory that is not a
  collection, instead of ignoring it silently.
- `apply` handles collections in a fixed order, so its output is the same on
  every run.
- The vendored schema is regenerated from platform v0.20.0. The only change is
  `nebula_hosts.revoked_certificates` and `retired_certificates`, which `pull`
  and `edit` already left alone (0.7.1); they are now checked against the
  schema rather than listed as expected.

### Fixed

- `apply` reported success when it created a record but could not write the
  new id back into the file, and the next `apply` created the record again. It
  now counts that as a failure and tells you the id to add.
- When a batch of creates failed in a way that left it unknown whether the
  server had committed it (a timeout, a dropped connection, a proxy error),
  `apply` re-sent every record one at a time and could create each twice. It
  now re-sends only when PocketBase itself refused the batch, and otherwise
  lists the files to check.
- The `stone` agent skill named JSON flags that do not exist: `--schema` (gone
  with message schemas) and `--firewall_inbound` (the flag is
  `--firewall-inbound`). It now names `--metadata-schema` and
  `--firewall-inbound`.

## [0.7.1] - 2026-11-14

**Ready for pb-nebula v0.6.0.** That release keeps the certificates a Nebula
host no longer holds in two new columns and builds every peer's blocklist from
them. `pull` no longer writes them, and `edit` no longer sends back fields you
did not change, so neither can lift a revocation. Upgrade before your platform
moves to pb-nebula v0.6.0, and see **Upgrading** if you keep a pulled
workspace.

### Upgrading

- **Delete the `revoked_certificates:` and `retired_certificates:` keys from
  every file under `nebula_hosts/`** in a workspace pulled from a platform on
  pb-nebula v0.6.0 or newer. Earlier versions of `stone` pulled them, and
  `apply` sends back whatever is in the file (see Fixed).

### Changed

- **The drift tests accept a `workspaceOmit` entry for a field newer than the
  vendored schema** if `notYetVendored` (in `cmd/sync_test.go`) lists it. The
  vendored schema is platform v0.19.1, which is on pb-nebula v0.5.1. Each entry
  fails the test once a refreshed schema has the field.

### Fixed

- **A stale workspace file no longer lifts a Nebula revocation.** pb-nebula
  v0.6.0 keeps the certificates a host no longer holds in
  `nebula_hosts.revoked_certificates` and `retired_certificates`, and builds
  every peer's `pki.blocklist` from them. `pull` wrote both, and `apply` sends
  back every key in a file, so applying an older pull replaced the lists, and
  the next config regeneration dropped any revocation made since. `pull` now
  leaves both out. `TestRevocationStateIsNeverPulled` pins them.
- **`edit` sends only the fields you changed.** It used to PATCH the whole
  record back. That record was a copy from when the editor opened, so a change
  the server made in the meantime was overwritten: a re-issue lost its
  `revoked_certificates` entry, and a deactivation was undone by the stale
  `active: true`. If nothing changed, `edit` says so and sends nothing.

## [0.7.0] - 2026-11-14

**Caught up with platform v0.19.1.** The vendored schema the drift tests read
was from platform v0.11.0, and the tests passed on it. It is now generated from
a live server, so it also shows the fields pb-nats and pb-nebula add at boot.
Four fields the platform added since v0.11.0 had no flag. A stale workspace
file no longer reactivates a decommissioned device. See **Upgrading** if you
keep a pulled workspace.

### Upgrading

- **Delete `organizations/`, `nats_accounts/` and `nebula_ca/` from a workspace
  pulled as an owner or admin**, and any `memberships/` file for another
  organization. `pull` no longer writes them, but `apply` still sends the files
  that are there, and each one fails with a 404.
- **Delete the `active:` line from every file under `things/`, `nebula_hosts/`
  and `organizations/`** in an existing workspace. Earlier versions pulled it,
  and `apply` sends back whatever is in the file (see Fixed).

### Added

- **`nats-export --allowed-importers`**: the account public keys allowed to
  import a `token_req` export. pb-nats signs the activation token for each
  listed account that imports it. Removing a key revokes it. Needs pb-nats
  v0.3.3 or newer.
- **`nebula-host --additional-host-ports`** (more addresses peers dial, beyond
  `--public-host-port`), **`--advertise-addrs`** (more addresses this host
  reports, for example behind 1:1 NAT) and **`--local-allow-list`** (which of
  its own addresses this host reports, in Nebula's format). All three are JSON,
  and need pb-nebula v0.4.0 or newer.
- **`scripts/vendor-schema.sh [platform-checkout]`** regenerates
  `cmd/testdata/schema.json`. It builds the platform, seeds a throwaway
  database, starts it and lists every collection over the API. It replaces the
  `cp ../platform/schema.json` refresh.

### Changed

- **`pull` writes only what the caller can apply back.** `organizations`,
  `nats_accounts` and `nebula_ca` are pulled only for a Platform Operator (or a
  superuser), because their update rules admit no other role. Memberships are
  filtered to the current organization: the platform also lists the caller's
  own memberships in other organizations. Before, an owner or admin who ran
  `pull` and then `apply` got a 404 for every one of those records. `pull`
  says what it skipped.
- **`pull` leaves out `nats_account_exports.revocations`.** pb-nats writes it
  when a key leaves `allowed_importers`. A stale copy applied back would drop
  a later cutoff, and so lift a revocation.
- **The drift tests no longer keep a list of library-owned fields.** The
  generated schema has them. The tests now also fail on a `routeOnlyFields`
  entry for a field the platform no longer has, and when `operatorOnlyUpdate`
  (in `cmd/sync.go`) disagrees with the update rules in the schema.

### Fixed

- **A stale workspace file no longer reactivates a decommissioned device.**
  `pull` wrote `things.active`, and `apply` sends back every key in a file, so
  an admin who deactivated a Thing in the console had it reactivated, with
  working NATS and Nebula credentials, by the next `apply` of an older pull.
  `pull` now leaves out every `active` flag the platform acts on:
  `things.active`, `nebula_hosts.active` and `organizations.active` join
  `nats_users.active` and `nats_accounts.active`.
  `TestEdgeTriggeredFlagsAreNeverPulled` pins the list. A hand-written
  `active: false` still applies.
- **The docs no longer call `apply` transactional.** The README and SKILLS.md
  said it sent records through PocketBase's transactional batch API. The
  platform leaves batch requests off by default, and a refused or failed batch
  is re-sent one record at a time, so records before a failure stay applied.
  The behaviour is unchanged; the docs now describe it.
- **The README's install pin** said `VERSION=0.1.0`. It now names this release.

## [0.6.1] - 2026-11-12

Follows platform v0.17.0, which removed the route `stone nebula cert-audit`
called, so the command could only fail. A patch rather than a minor for that
reason. The `nebula-network` help text now says a network's `cidr_range` is
fixed once created; the platform refuses a change.

### Removed

- **`stone nebula cert-audit`.** The platform removed
  `GET /api/org/nebula/cert-audit`, which found certificates signed by
  pb-nebula before v0.3.0. pb-nebula logs any active host whose certificate no
  longer matches its network at start-up; fix it with
  `stone nebula-host update <hostname> --renew`.

## [0.6.0] - 2026-10-12

**The platform makes the codes now.** `thing provision` no longer needs
`--code`: leave it out and the platform generates one under the type's prefix,
such as `CA-9KD-4PX`, which `provision` prints. Thing and Location types gain
`--prefix`, and a code lookup ignores case.

**`revoke` never suspended anyone, and the help text said it did.** Since
pb-nats v0.2.1, `revoke` is the "these credentials leaked" button: a new key
pair, the old public key on the account's revocation list, and a working
replacement on the same record. The identity stays active. Suspending is
`active`, which this CLI refused to expose because pb-nats once ignored it.

**Caught up with platform v0.11.0.** No command or flag changes for it, but
several answers the platform gives do, and the help text now says so. A NATS role limit
of 0 is refused, and an omitted one is -1. An empty permission list grants
nothing. A deactivated Thing's identities cannot be brought back on their own.
See **Upgrading** if you keep a pulled workspace.

### Upgrading

- **A workspace pulled before platform v0.11.0 may hold `0` limits** on NATS
  roles created without them. `stone apply` now fails on those records with a
  400 naming the field. Pull again (the platform upgrade turned them into -1),
  or set them to `-1` by hand.

### Added

- **Platform ADR 0003: generated codes.** `--code` is optional on
  `thing provision`, as it already was on `thing create` and
  `location create`: omitted, the platform generates one under the type's
  prefix (`CA-9KD-4PX`) and `provision` prints it. `thing-type` and
  `location-type` gain `--prefix` (1–4 capitals; Thing and Location prefixes
  must differ). Help text says a code and a Thing's or Location's `--type` are
  frozen once set.
- **`stone nats-user update <username> --active=false`** suspends an identity:
  pb-nats revokes its key and issues nothing back. `--active=true` reactivates
  it with a fresh credential. Owner/admin. `active` is still omitted from
  `pull`, now for the trigger reason: pb-nats acts on the change, so a stale
  value re-applied would suspend or un-suspend someone.

### Changed

- **A code lookup ignores case.** `stone thing get ca-9kd-4px` finds
  `CA-9KD-4PX`. The platform's code uniqueness ignores case too, so the folded
  match cannot find two records. Every other lookup key is still exact.
- **The vendored `schema.json` is refreshed**, to platform v0.11.0.
  `things.photo` and `locations.photo` are file fields and join `floorplan` and
  `logo` as deliberately not flags. `locations.path` (ADR 0004) is written only
  by the server, so it is not a flag either: filter on it, as in
  `stone location ls --filter 'path~"/BD-3/"'` for everything under `BD-3`.
  The three `allow_response` fields on NATS roles are now declared by the
  platform, so they leave the drift test's list of library-owned fields. Their
  flags are unchanged.
- **`pull` leaves out `locations.path`.** The server overwrites whatever is
  sent, and moving an ancestor rewrites it, so a pulled copy only goes stale.
- **Help text follows the platform's answers:**
  - NATS role limits: `-1` or omitted means no per-user limit, and the
    account's limit still applies. It is not "unlimited". `0` is refused.
  - NATS account limits: `-1` is unlimited and `0` is refused, except on the
    JetStream pair, where `0` turns JetStream off.
  - NATS role permissions: an empty list grants nothing (pb-nats v0.3.0).
    `[">"]` is everything, and a role that sends requests needs `_INBOX.>`.
    A user's own permissions add to the role's.
  - `nats-user --active=true`, `--regenerate` and `--revoke`, and
    `nebula-host --active=true` and `--renew`, are refused while the linked
    Thing is deactivated. `--renew` is refused on an inactive host too
    (pb-nebula v0.3.3).
  - `membership --nats-user`: owner and admin choose the link, and a member
    can only keep or clear its own.
  - `organization --active=false` suspends the organization's NATS account and
    does nothing else.

### Fixed

- **`--max-data` help** on `nats-role` and `nats-account` no longer promises a
  limit: nats-server never enforces it. **`--allow-response-max` help** says
  `0` means one response, which is what pb-nats signs, not "server default".
- **`--revoke` help** says it retires the current key and issues a replacement,
  and points at `--active=false` for suspending. `--regenerate` says it re-signs
  for the same key and does not retire a leaked file.
- **`thing --active` help** names all four effects of decommissioning: blocked
  sign-in, killed tokens, the linked NATS identity suspended, the linked Nebula
  host blocklisted on config redeploy.
- **`nats creds rotate` help** says rotation re-signs for the same key and is
  refused while the identity is suspended, and no longer calls the `dashboard`
  role by its old name.
- **README:** the Quickstart's `pull --set-workspace .` pulled nothing (the flag
  is a bool, so `.` became a collection filter) — it is now
  `pull --workspace . --set-workspace`. Config paths are correct on macOS
  (`~/Library/Application Support`) and Windows (`%LOCALAPPDATA%`). A key
  lookup with no match does not list candidate ids. The advice for credentials
  disclosed by a pre-0.4.0 `pull` now says `--revoke`, not `--regenerate`.

## [0.5.1] - 2026-09-22

**The one place 0.5.0 missed.** The first thing you see after `stone auth login`
is your current organization, and it was still a bare id. It is now the code,
with the name and id beside it. Nothing you type changes, and neither does
`-o json` / `-o yaml` output.

### Changed

- **The current organization prints as a code after login, too.** 0.5.0 gave
  `org ls`, `org switch` and relation columns the code, but `auth login`,
  `auth whoami` and `context show` still printed `current_organization` as a
  bare id. They now print `acme (Acme Industries) [r03ixjyfs4fbkp2]`.

  **`context.yaml` still stores the id**: it mirrors
  `users.current_organization` on the server and is what every org-scoped filter
  compares against, so this is display only. The label is a best-effort lookup
  with a 5-second limit — offline, or with an expired session, it falls back to
  the bare id rather than to nothing. `org current` is unchanged; its line keeps
  the id first for anything reading it by position.

- **`invite accept` names the organization you joined by code**, and its
  `next: stone org switch …` hint carries that code, so it can be pasted as-is.

## [0.5.0] - 2026-09-19

**Ids were for the machine; this release gives the human the codes back.** A
relation used to print as a 15-char PocketBase id — `stone thing ls` showed a
`TYPE` column of `pbc247972991`-shaped strings that nobody recognises. Table and
`get` output now print the target's natural key, and organizations are addressed
by their code throughout: in the column, at `org switch`, and at
`organization get`.

One rule connects the two changes, and it is worth stating because it also says
what is *not* in them: **the value you see is the value you may type.** So
`-o json` and `-o yaml` are untouched — they are the scripting surface and still
return exactly what the server sent, relation ids and all — and create/update
flags still take ids. Reading is where the ids were unreadable; writing is where
they are unambiguous.

### Changed

- **Organizations are addressed by code.** `org ls` gained a `CODE` column and a
  header, `org switch` takes a code, and an `ORGANIZATION` relation column shows
  one:

  ```
  $ stone org ls
  CURRENT  CODE           NAME             ID
  *        acme           Acme Industries  r03ixjyfs4fbkp2
           warehouse-ops  Warehouse Ops    id5m2ymebgp4bkd

  $ stone org switch warehouse-ops
  switched to warehouse-ops (id5m2ymebgp4bkd)
  ```

  The code is the platform's root identifier — globally unique, baked into
  signed account JWTs and into the NATS subject namespace (ADR 0002), printed on
  a sticker. Making it the organization's `LookupKey` is what makes the relation
  column show it, so this follows the same rule as the change above: the value
  you see is the value you may type.

  **`name` still resolves**, so `org switch "Warehouse Ops"` and
  `organization get "Warehouse Ops"` are unaffected. That needed a new
  `AltLookupKeys` on the spec, and keys are tried one query at a time rather than
  OR-ed into one filter — `organizations.code` and `organizations.name` are both
  unique columns, so a combined query could match two different records and
  force the CLI to refuse a lookup that is perfectly well defined. The code is
  tried first, so an organization *coded* `acme` deterministically beats a
  different one merely *named* `acme`.

  `org switch` now resolves through the same `resolveRecordID` every other
  positional lookup uses, instead of its own copy of the logic — which is how it
  gained id-fallback and the multi-match error message for free.

  Two smaller changes ride along. `org ls` prints a header and aligned columns
  like every other `ls` in the CLI, where it used to print a bespoke
  `* <id>  <name>`; `-o json` is unchanged. And `pull` names organization files
  by code now (`acme.yaml`, not `Acme-Industries.yaml`) — an existing workspace
  will gain the new file beside the old one on the next pull, and the stale one
  is safe to delete.

- **Relations read as codes instead of PocketBase ids.** `stone thing ls` showed
  `TYPE` and `LOCATION` as 15-char ids; it now shows `temp-sensor` and `hq`.
  Seven specs had at least one column of raw ids — things, locations,
  memberships, nats-users, nebula-networks, nebula-hosts and organizations —
  and a column of ids is a column nobody can read.

  PocketBase resolves it in the same query via `expand`, so this costs no extra
  round trip. The label is the target entity's `LookupKey` — the same key you
  would type at `get`/`update`/`delete` — chosen by the collection name the
  server puts in the expanded record, so there is one definition of "the natural
  key for this entity" rather than a second one written next to each relation.

  **`-o json` and `-o yaml` are unchanged.** They are the scripting surface and
  return byte-for-byte what the server sent; the `expand` parameter is not even
  added to those requests. `--fields id -o json` is still how you discover an id,
  and it is now also how you read a relation id back out. `edit` and `pull` are
  untouched for the same reason: what `edit` opens in `$EDITOR` is PATCHed back,
  and the workspace keys on ids.

  **Create and update still take ids.** Relation flags are unchanged. Reading is
  where the ids were unreadable; writing is where they are unambiguous.

  Two details worth knowing. `users` has no entity of its own, so a `user` or
  `owner` column falls back to `email`, then `name` — PocketBase masks an auth
  record's email unless it is your own, so a colleague shows as their name. And
  a blank relation cell means the relation is unset **or** you cannot read the
  target; `-o json` tells them apart.

  Every behaviour this relies on was checked against a running platform rather
  than assumed, because each failure here is silent. The one that decided the
  design: a relation the caller may not read is simply absent from the response
  and the request still returns 200 — even with the target collection's
  `viewRule` set to null — so expansion cannot break a command that would
  otherwise work, and the code carries no fallback path it would never take.


## [0.4.0] - 2026-09-19

**Two things that looked like success and were not.** `stone pull` wrote live
NATS and Nebula credentials into the workspace — the directory this project's
own docs tell you to commit to `git`. And an expired session was
indistinguishable from an empty organization: PocketBase serves a token it will
not accept as a *guest*, so every list came back empty with exit status 0.

**If you have ever run `stone pull`, this release asks something of you**: the
credentials it wrote are in your workspace and in its history. See **Fixed**
for what to re-mint. Upgrading stops new ones being written; it cannot unwrite
the old.

It also catches the CLI up to platform **v0.8.0** — `stone activity`, the tenant
feed of who changed what — and adds `stone invite accept`, which was the one
documented tenant route with no command behind it.

### Fixed

- **An expired session looked exactly like an empty organization.** PocketBase
  does not refuse a token it will not accept — it serves the request as a guest.
  Every list rule then filters the result down to nothing and the response is
  `200` with an empty array. So a context whose token had aged out printed a
  table header and no rows, `stone org ls` said *"no organizations visible to
  this user"*, `stone pull` reported `pulled 0 records` and exited zero, and
  nothing anywhere said the word "login". Found by running the new build against
  a real deployment: the context had been dead for three weeks and every command
  had been answering confidently.

  The CLI now refuses an expired token before sending it, naming the expiry and
  the command that fixes it. It reads the token's own `exp` claim rather than a
  stored timestamp, so contexts written before this change are covered too.
  `stone auth whoami` grew a `session:` line for the same reason — "am I still
  logged in" is the question it is asked, and it used to answer from local state
  that could not tell. `auth login` now records the expiry on the context as
  well, but nothing depends on that.

  A token whose expiry cannot be parsed is sent as-is. "Unknown" is not
  "expired", and refusing one this CLI could not read would turn a claim rename
  into an outage.

- **`stone pull` wrote live credentials into the workspace.** PocketBase
  withholds the fields the schema marks hidden — every `private_key` and `seed`
  — so the leak was not those. It was the material the API legitimately returns
  to an owner or admin, written to YAML in a directory the README tells you to
  put in `git`:

  - `nats_users.creds_file` **is** the credential. A user JWT and an nkey seed:
    the same bytes `stone nats sync-context` deliberately writes under `0600`,
    written here under `0644`, once per NATS identity in the organization.
  - `nebula_hosts.config_yaml` carries the host's Nebula private key inline.
    pb-nebula documents this itself — the standalone `private_key` column can be
    encrypted at rest and is hidden from the API, and the rendered config
    containing the same key is neither.
  - `invites.token` is a bearer credential that redeems into a membership.

  `pull` now drops those, along with the server-generated certificates, JWTs and
  action triggers on the same collections, and prints what it left out per
  collection. The full list is in the README.

  This is a **pull-side** filter only: a hand-written `revoke: true` still
  applies, so nothing here removes a capability.

  **If you have pulled before, the values are already in your workspace and in
  its git history.** Treat them as disclosed — re-mint with
  `stone nats-user update <username> --regenerate` and
  `stone nebula-host update <hostname> --renew` (which mints a fresh keypair,
  not just a certificate), and delete any invitation whose token was written
  out.

  The server-generated half was a correctness bug as well as a disclosure one:
  `apply` sends back every key in a file, so a pulled certificate is a stale
  value racing whatever the server has rotated to since.

### Added

- **`stone activity`** (`ls` / `get`) — the platform's tenant activity feed,
  added in platform v0.8.0 and missing here since. Actor, action, record and
  timestamp, scoped to your organization and readable by every role.

  Read-only because it is read-only everywhere: all three write rules on the
  collection are nil, so it cannot be forged or rewritten through the API by
  anyone, tenant or operator. It is deliberately not `audit_logs`, which stays
  operator-only and carries full record snapshots; this carries no values at
  all.

  It lists newest-first without being asked — a feed in insertion order is a
  feed nobody can read — and it is excluded from `pull`/`apply`, because a
  declarative workspace has nothing to say about a log of what already happened.
  `--filter 'resource_id="<id>"'` is the one to know: it answers "who touched
  this device".

- **`stone invite accept <token>`** — redeem an invitation, wrapping the
  platform's `POST /api/org/invites/accept`. Every other side of the invitation
  flow was already here; the redeeming end was reachable only through the
  console, which left the CLI unable to finish the one flow it could start.

  The token is the `?token=` value from the invitation link, not the invite
  record's id, and the invitation is matched to the caller by email address.
  Redeeming sets `current_organization` only when it was blank, so the command
  points at `stone org switch` afterwards — which is also what writes the
  nats-cli context the new membership has no creds for yet.

- **`--limit` on every `ls`.** A single page rather than a truncated fetch, so
  it reaches the query: without it `ls` pages through every matching record,
  which is the wrong thing to ask of a server holding 40,000 things when you
  wanted the newest ten.

- **A drift test for collections, not just fields.** The three existing schema
  tests all start from `entitySpecs`, so a collection the CLI models *nothing*
  for is a collection no test looks at — the suite stays green and the feature
  is simply missing. That is exactly how `activity` went unnoticed through a
  schema refresh. A new platform collection now fails until someone writes a
  spec for it or records in `notAnEntity` why it has none.

### Changed

- **A 401 now says what to do about it.** PocketBase phrases it as "The request
  requires valid record authorization token to be set", which is accurate and
  tells nobody anything. This is the belt to the expired-token check's braces:
  it covers the endpoints that *do* answer 401 rather than serving a guest. A
  403 deliberately gets no hint — that one means the token is fine and the role
  is not, and logging in again would not change it.

- **An unknown-collection 404 names the likely cause.** PocketBase answers
  "Missing collection context." when a collection does not exist, which reads
  like a client bug and is nearly always the opposite — a CLI that knows about a
  collection the deployment has not got yet. `stone activity` against a
  pre-v0.8.0 server is exactly that case. A plain missing *record* is left
  alone; blaming the server version there would send someone checking a release
  they do not need to check.

- **The vendored schema is refreshed to platform v0.8.0** (was v0.6.0).

- An entity with no write verb is described as `Read <plural> records` rather
  than `Manage` in `stone --help`.

## [0.3.0] - 2026-09-17

### Removed

- **The `leaf-node` entity.** The platform dropped its `leaf_nodes` collection:
  an edge site is now an ordinary Thing whose agent has its leaf capabilities
  turned on, and the JetStream domain is computed from the Thing's `code` rather
  than stored. Gone here with it: `stone leaf-node` in every alias form, and
  `--synced-collections`, which was that entity's only multiselect field.

  This one did **not** fail quietly the way the `message-schema` removal below
  did — the collection is gone, so every `leaf-node` subcommand 404s. It also
  broke `stone pull`, which walks `entitySpecs` and returns on the first
  collection error: the pull wrote every other collection and then exited
  non-zero, which is a GitOps workflow that looks like it half-worked because it
  did.

  Existing `nats_users` and `nebula_hosts` rows that belonged to a leaf node
  are deliberately left working by the platform's migration — they are live
  credentials at real sites. Deactivate them from the console once each site runs
  against its Thing. Deactivate, not delete: revoking a Nebula certificate needs
  the record in the database to fingerprint it.

- **The `message-schema` entity, and the fields that pointed at it.** The
  platform dropped its `message_schemas` collection along with
  `thing_types.capabilities`, `thing_types.nats_role` and
  `thing_type_operations.schema`; nothing validated a payload against a stored
  schema at either end, and `nats_role` was a bridge to runtime NATS
  permissions that was never wired up. Gone here too: `stone message-schema`,
  `--capabilities` and `--nats-role` on `thing-type`, `--schema` on
  `thing-type-operation`, and `message_schemas` as a `--synced-collections`
  choice. **These flags did not fail before — PocketBase discards a write to a
  field a collection does not have, so they reported success and did nothing.**
  Per-operation `--capability` is unaffected and remains the place a capability
  is declared.

### Added

- **`stone thing provision`** — create a Thing and mint its NATS identity and
  Nebula host in **one server-side transaction**, wrapping the platform's
  `POST /api/org/things`.

  It sits beside `thing create` rather than replacing it. `create` writes one
  inventory record, which is what `apply` needs; `provision` stands a device up
  on the network. Doing that as three client calls is what the route exists to
  replace — a failure on the third left a signed NATS credential and an allocated
  overlay IP with nothing referencing either. The atomicity is real rather than
  decorative: pb-nats signs and publishes on `AfterCreateSuccess`, which
  PocketBase defers to transaction completion, so a rollback means NATS was never
  told anything happened.

  `--nats-mode` and `--nebula-mode` each take `none` (default), `auto` or
  `link`. `auto` NATS uses the organization's active account and its default
  role unless `--nats-role` names another; `auto` Nebula requires
  `--nebula-network` and `--nebula-ip`, because the route does not allocate an
  overlay address. `link` attaches an existing identity by id.

  The Thing's email (`<code>@<org-code>.thing.local`) and password are generated
  server-side, and the password is printed **once** — PocketBase stores only its
  hash. Attaching either identity requires owner or admin; a member may provision
  with both modes left at `none`.

- **`stone nebula`**, for the two overlay operations that are not record writes.

  `stone nebula ca-rotate prepare|commit|finish` rolls the organization's Nebula
  CA. It is a route (`POST /api/org/nebula-ca/rotate`) because
  `nebula_ca.updateRule` is operator-only — permitting the trigger through an
  update rule would mean a deny-list over the certificate, the private key and
  the rest of the CA material, on the record holding the trust anchor for the
  whole mesh.

  Three steps, and the wait between them is the feature. Nebula verification is
  mutual — each peer checks the other against its *own* local CA pool, with no
  chain and no fallback — and hosts pull their config on their own schedule, so
  one write carrying both the new trust bundle and the new certificate splits
  the mesh until propagation finishes. `prepare` publishes trust and moves no
  issuance, so it is reversible; `commit` switches issuance and re-signs every
  active host; `finish` drops the outgoing CA and is refused while any active
  host still holds one, naming the host.

  `stone nebula cert-audit` lists active hosts whose certificate no longer
  matches their network. pb-nebula signed host certificates at `/32` until
  v0.3.0, and Nebula builds a host's overlay route from the network in its
  certificate — so such a host reaches no peer while looking entirely healthy:
  active, in date, certificate present, config rendered, nothing logged. An
  edited `overlay_ip` lands a host here too. It is a route
  (`GET /api/org/nebula/cert-audit`) because answering it means parsing a Nebula
  certificate, which no client can do.

  Fix one host at a time with `stone nebula-host update <hostname> --renew`,
  redeploying each config as you go. There is deliberately no bulk verb:
  re-signing moves a certificate's fingerprint, and a fingerprint is what the
  revocation blocklist matches, so a sweep rewrites every peer config in the
  mesh.

- **Seven new `nebula-host` flags**, from pb-nebula v0.3.0: `--is-relay`,
  `--unsafe-networks`, `--unsafe-routes`, `--preferred-ranges`, `--mtu`,
  `--tun-device` and `--renew`. `is_relay` joins the `ls` columns, which now
  badge lighthouse and relay separately — a host can be both.

  `--unsafe-networks` and `--unsafe-routes` are two halves of the same feature
  living on *different* hosts: the first is signed into the gateway's
  certificate and authorizes it to route that subnet, the second goes on each
  host that wants to reach it. Neither derives the other.

  **These require a platform on pb-nebula v0.3.0 or newer** (the platform pins
  v0.3.2). Against v0.2.0 they name fields the collection does not have, so
  PocketBase discards the write and the command reports success — the same
  failure the `message-schema` removal above describes.

- **`routeOnlyFields` in the schema drift guard.** The existing tests catch a
  flag for a field that does not exist. They cannot catch a flag for a field
  that *does* exist and that a tenant is not allowed to write — the write simply
  404s at the rule layer, on a command that looks like every other update. That
  is the shape `nebula_ca.rotate` would take if anyone added a `--rotate` flag,
  and the `nats_accounts` signing-key triggers have been in that position all
  along with only a prose note guarding them.

- **`--code` on `organization`,** and `code` in its `ls` columns. The one
  globally unique identifier in the ecosystem: derived from the name when
  omitted, immutable once set, and baked into signed NATS account JWTs and
  printed labels — so an operator needs to be able to read it back. This had
  been missing since the platform added the field; the drift guard below is
  what found it.

### Changed

- **The vendored platform schema is refreshed again** (`cmd/testdata/schema.json`,
  now platform `754e421`). The drift guard caught `leaf_nodes` and nothing else
  across roughly twenty-five platform commits, which is the outcome the fixture
  exists to produce: one loud failure naming the collection, and silence about
  every field that did not move.

- **`thing create --active=false` is documented as the no-op it now is.** The
  platform's `hooks/active_flag.go` forces `active = true` on every Thing
  create, because `things.authRule` is `active = true` and a PocketBase bool has
  no schema default — an omitted field would land as false and the device could
  never authenticate. Deactivation is an update, and only an update. No flag
  changed; the help text and `CLAUDE.md` now say so.

- **Every write to `organization` is operator-only.** `organizations.deleteRule`
  lost its `owner = @request.auth.id` branch, joining `updateRule` and
  `createRule`, so delete was the last verb an org owner could reach. The verbs
  are left full rather than trimmed, because operators use this CLI too — for a
  tenant, all three now 404 at the rule layer. The spec comment says which and
  why.

### Fixed

- **Every error the CLI printed ended in `(0)`.** PocketBase sends the status as
  `status`; `PBError` only read `code`, which nothing populates. So the number
  in every error message was zero, and the distinction that matters most —
  a 400 from a validator versus a 404 from an update rule — was invisible. Both
  names are read now, with the HTTP status as a fallback.

- **Refreshed the vendored platform schema** (`cmd/testdata/schema.json`), which
  is what the drift tests check the field table against. It was three platform
  changes behind. Worth recording that the guard did its job unprompted: told
  only to refresh the fixture, it named all four removed fields, the collection
  that no longer exists, and the one field the CLI had never caught up to.

- **A stale comment on `--managed`** said the helpdesk export is remapped to
  carry the org **id**. It has carried the org **code** since the platform's
  ADR 0002.

## [0.2.0] - 2026-08-25

NATS was broken on Windows and macOS, in two ways that hid each other. If you
run either, this release is the reason to upgrade.

### Fixed

- **`sync-context` wrote nats-cli contexts where nats-cli does not read them.**
  stone resolved the directory with `xdg.ConfigHome`, which follows platform
  convention — `%LOCALAPPDATA%` on Windows, `~/Library/Application Support` on
  macOS. The nats tooling uses its own rule instead: `$XDG_CONFIG_HOME`, else
  `~/.config`, on every OS. So `sync-context` printed a path and reported
  success while writing to a dead drop, and the next command failed with
  `unknown context`. On Linux the two rules coincide, which is why this went
  unnoticed. Contexts now go where `nats` reads them; a stale file left at the
  old location is removed and named in the output, but only after stone
  confirms it wrote the file itself.

- **NATS commands silently connected to the wrong server.** With no
  `nats_context` set, stone passed an empty name to `natscontext.Connect`,
  whose documented behaviour is to fall through to whatever
  `nats context select` points at — or to `localhost:4222` when nothing is
  selected. `stone nats sub` would connect to an unrelated server and report
  `listening`, indistinguishable from a subject with no traffic. An unset or
  unresolvable context is now an error that names the path it looked for.

- **Async server errors were swallowed.** No `ErrorHandler` was registered, so
  `Permissions Violation for Subscription to ...` — the other reason a `sub`
  sits silent — never reached the user. Every connection now reports async
  errors, disconnects, and reconnects on stderr, and `sub` flushes the
  subscription and checks it survived before claiming to listen.

### Added

- **`--nats-context <name>`**, a persistent flag, to connect with a specific
  nats-cli context for one command. This is the deliberate override that
  replaces the accidental fallback above.

- **`stone context show` reports the NATS context file**: its full path, or
  `MISSING` plus the command that regenerates it.

- **Tests.** The repo had none, so CI's `go test ./...` ran over nothing. The
  entity table is now checked for internal consistency — dispatchable field
  types, known verbs, a `LookupKey` that names a real field, no flag colliding
  with one a command registers itself, no command name or alias claimed twice —
  and separately against a **vendored copy of the platform's schema**
  (`cmd/testdata/schema.json`), in both directions: a flag for a field the
  platform does not have, and a platform field the CLI neither exposes nor
  explains. Refresh the copy with
  `cp ../platform/schema.json cmd/testdata/schema.json`.

  This closes the drift the docs have always warned about: the field list is
  hand-maintained, and until now nothing would tell you it had fallen behind.

  The NATS context path has a guard of its own: a test writes a context through
  the real sync path and asserts `natscontext` can then find it by name. That
  is the contract the bug above broke, and it is the kind that only fails on an
  OS the author is not using.

## [0.1.0] - 2026-08-22

First tagged release, and the first one you do not have to compile yourself.
The CLI has been in use against the platform for months; this tag marks the
point at which it is packaged for other people to run.

### Added

Summarising the state at first tag rather than the path to it:

- **Contexts.** Named bundles of server URL, auth token, current organization,
  optional NATS context and optional workspace path, under
  `$XDG_CONFIG_HOME/stone/`, with `0600` on anything secret-bearing. One binary
  points at `local`, `staging` and `prod` without re-typing connection details.
- **Auth and organizations.** `auth login` / `whoami` / `logout`, and
  `org switch`, which updates `users.current_organization` **on the server** so
  the console and the CLI agree on context.
- **Typed CRUD over the platform's collections.** Things, locations, both type
  collections, the thing-type contract graph, message schemas, memberships,
  invites, the `nats_*` and `nebula_*` collections, and leaf nodes — generated
  from one declarative table, so every entity behaves the same way and the name
  aliases are forgiving. Lookup by 15-char id or by natural key (`code`, `name`,
  `hostname`).
- **Declarative workspaces.** `pull` writes one YAML file per record;
  `apply` reconciles them back through PocketBase's transactional `/api/batch`.
  Idempotent, and it never deletes — a one-way additive upsert, not a
  convergence loop.
- **NATS, JetStream and KV.** `nats pub/sub/req`, `kv` get/put/del/ls/watch plus
  bucket lifecycle, and `js stream` management, reusing your existing `nats` CLI
  contexts so JetStream domains are honoured.
- **Per-organization NATS credentials.** Credentials are per-membership on this
  platform, so `org switch` re-issues the local `.creds` and a matching
  `nats` CLI context. `nats creds rotate` rotates your own through the
  platform's dedicated route, which every role may call.
- **Scripting discipline.** `-o table|json|yaml`, structured output on stdout and
  human messages plus generated passwords on stderr, so
  `stone thing create … --random-password -o json | jq .id` does the right thing.
- **`SKILLS.md` and a Claude Code skill**, describing the same command surface
  for humans and for an assistant driving the CLI.

### Notes

- **The field list is hand-maintained**, not derived from the platform's
  `schema.json`, so a given release can lag a platform release. If a field
  exists in the console but has no flag here, that is why — see `cmd/entity.go`.
- `auth login` is interactive by design; credentials cannot be discovered by the
  CLI, which is also what stops an assistant authenticating as you.

[Unreleased]: https://github.com/stone-age-io/stone-cli/compare/v0.16.0...HEAD
[0.16.0]: https://github.com/stone-age-io/stone-cli/compare/v0.15.1...v0.16.0
[0.15.1]: https://github.com/stone-age-io/stone-cli/compare/v0.15.0...v0.15.1
[0.15.0]: https://github.com/stone-age-io/stone-cli/compare/v0.14.1...v0.15.0
[0.14.1]: https://github.com/stone-age-io/stone-cli/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/stone-age-io/stone-cli/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/stone-age-io/stone-cli/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/stone-age-io/stone-cli/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/stone-age-io/stone-cli/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/stone-age-io/stone-cli/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/stone-age-io/stone-cli/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/stone-age-io/stone-cli/compare/v0.7.1...v0.8.0
[0.7.1]: https://github.com/stone-age-io/stone-cli/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/stone-age-io/stone-cli/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/stone-age-io/stone-cli/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/stone-age-io/stone-cli/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/stone-age-io/stone-cli/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/stone-age-io/stone-cli/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/stone-age-io/stone-cli/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/stone-age-io/stone-cli/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/stone-age-io/stone-cli/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/stone-age-io/stone-cli/releases/tag/v0.1.0
