package cmd

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/stone-age-io/stone-cli/internal/ctx"
	"github.com/stone-age-io/stone-cli/internal/pb"
	"gopkg.in/yaml.v3"
)

// generatePassword returns a 32-char URL-safe random password (24 bytes of
// crypto/rand, base64-encoded without padding). Comfortably above PB's
// 8-char minimum.
func generatePassword() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// FieldType is the typed flag value for an entity field.
type FieldType string

const (
	FString  FieldType = "string"
	FInt     FieldType = "int"
	FBool    FieldType = "bool"
	FJSON    FieldType = "json"        // accepts inline JSON, @file, or - (stdin)
	FID      FieldType = "id"          // a single PocketBase relation id
	FIDs     FieldType = "ids"         // a list of PocketBase relation ids (multi-relation)
	FSelect  FieldType = "select"      // one of Values
	FMSelect FieldType = "multiselect" // subset of Values
)

// Field declares one flag for an entity.
type Field struct {
	Name     string // JSON key on the PB record
	Flag     string // kebab-case CLI flag (default: Name with _ → -)
	Type     FieldType
	Required bool // required on create
	Help     string
	Values   []string // for select/multiselect
	// Target is the collection an FID/FIDs field points at. When it is set, the
	// flag takes what a positional argument takes -- an id or that entity's
	// natural key -- and resolveRelationFlags turns it into an id. Empty for a
	// relation to a collection with no EntitySpec (users), which stays id-only.
	// TestRelationTargetsMatchThePlatformSchema keeps it honest.
	Target string
	// AtFile lets a string flag take @path to read the value from a file: a
	// PEM key is several lines, and nebula-cert writes it to host.pub.
	AtFile bool
}

// EntitySpec defines a CRUD-able entity.
type EntitySpec struct {
	Name          string   // e.g. "thing"
	Plural        string   // e.g. "things"
	Collection    string   // PocketBase collection name
	OrgScoped     bool     // auto-inject organization on create
	KeyColumns    []string // table columns besides id
	Verbs         []string // empty = all of {ls, get, create, update, delete, edit}; otherwise the subset
	LookupKey     string   // record field accepted in place of an id on get/update/delete/edit ("" = id only)
	AltLookupKeys []string // further fields accepted in place of an id, tried after LookupKey
	DefaultSort   string   // PocketBase sort applied by `ls` when --sort is not given ("" = server order)
	Fields        []Field
}

func (s EntitySpec) hasVerb(v string) bool {
	if len(s.Verbs) == 0 {
		return true
	}
	for _, w := range s.Verbs {
		if w == v {
			return true
		}
	}
	return false
}

// syncable reports whether this entity belongs in a GitOps workspace.
//
// pull and apply both walk entitySpecs, so a spec the CLI cannot write is a
// directory of files apply would fail on: every record already has an id, so
// apply PATCHes it, and a collection with no update rule answers 404. The
// `activity` feed is the case that made this explicit -- it is append-only by
// construction, and a declarative workspace has nothing to say about a log of
// what already happened.
//
// Keyed on the verbs rather than a flag of its own, because the two say the same
// thing: if neither create nor update is offered, the CLI has no way to
// reconcile the record and never did.
func (s EntitySpec) syncable() bool {
	return s.hasVerb("create") || s.hasVerb("update")
}

// aliases returns alternate command names so users can type the singular,
// plural, hyphen, underscore, or collection form interchangeably.
// E.g. "nats-user" accepts: nats-users, nats_users, nats_user.
func (s EntitySpec) aliases() []string {
	cands := []string{
		s.Plural,
		s.Collection,
		strings.ReplaceAll(s.Name, "-", "_"),
		strings.ReplaceAll(s.Plural, "-", "_"),
		strings.ReplaceAll(s.Collection, "_", "-"),
	}
	seen := map[string]bool{s.Name: true, "": true}
	var out []string
	for _, c := range cands {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

func (s EntitySpec) field(name string) *Field {
	for i := range s.Fields {
		if s.Fields[i].Name == name {
			return &s.Fields[i]
		}
	}
	return nil
}

func (f Field) flagName() string {
	if f.Flag != "" {
		return f.Flag
	}
	return strings.ReplaceAll(f.Name, "_", "-")
}

// entitySpecs holds the first-class entity definitions. registerCRUD turns
// each into a command tree; pull/apply enumerate the same list.
var entitySpecs = []EntitySpec{
	{
		Name:       "thing",
		Plural:     "things",
		Collection: "things",
		OrgScoped:  true,
		KeyColumns: []string{"code", "name", "type", "location", "active"},
		LookupKey:  "code",
		Fields: []Field{
			{Name: "email", Type: FString, Required: true, Help: "thing's auth email (required by the things auth collection)"},
			{Name: "password", Type: FString, Required: true, Help: "thing's auth password (min 8 chars)"},
			{Name: "name", Type: FString, Help: "display name"},
			{Name: "code", Type: FString, Help: "stable short code; omit it and the server generates one under the type's prefix, e.g. CA-9KD-4PX (IMMUTABLE once set)"},
			{Name: "description", Type: FString, Help: "free-form description"},
			{Name: "type", Type: FID, Target: "thing_types", Help: "thing type code or id (FROZEN once set: fix a wrong type by delete and recreate)"},
			{Name: "location", Type: FID, Target: "locations", Help: "location code or id"},
			{Name: "metadata", Type: FJSON, Help: "arbitrary JSON metadata"},
			{Name: "floorplan_position", Type: FJSON, Help: "floorplan placement as JSON (e.g. {\"x\":12,\"y\":34})"},
			{Name: "nats_user", Type: FID, Target: "nats_users", Help: "NATS username or nats_users id"},
			{Name: "nebula_host", Type: FID, Target: "nebula_hosts", Help: "Nebula hostname or nebula_hosts id"},
			// Not a status label -- setting false decommissions the device in four
			// places at once (the platform's hooks/active_flag.go): the authRule
			// blocks new sign-ins, a tokenKey refresh kills the tokens already
			// issued, and the flag is mirrored onto the linked nats_users row
			// (pb-nats suspends it) and nebula_hosts row (blocklisted across the
			// CA once peer configs are redeployed). Owner/admin only.
			{Name: "active", Type: FBool, Help: "in service; false DECOMMISSIONS: blocks sign-in, kills issued tokens, suspends the linked NATS identity, and blocklists the linked Nebula host on config redeploy. Both identities stay down until this is true again (owner/admin)"},
			// Platform v0.27.0 (ADR 0010). A grant, not a label: the platform
			// checks it on every GET /api/me/inventory a Thing session makes, and
			// no hook acts on the change, so pull keeps it. Both things rules
			// refuse it from a member. POST /api/org/things takes no such field,
			// so a provisioned Thing gets it by a later update.
			{Name: "reads_inventory", Type: FBool, Help: "let this thing read the whole organization's inventory (every Thing and Location by code, name, type and path) through GET /api/me/inventory, as the history service does; off by default (owner/admin; platform v0.27.0+)"},
		},
	},
	{
		Name:       "location",
		Plural:     "locations",
		Collection: "locations",
		OrgScoped:  true,
		KeyColumns: []string{"code", "name", "type", "parent"},
		LookupKey:  "code",
		Fields: []Field{
			{Name: "name", Type: FString, Help: "display name"},
			{Name: "code", Type: FString, Help: "stable short code, ideally the name on the door (RM-204); omit it and the server generates one under the type's prefix (IMMUTABLE once set)"},
			{Name: "description", Type: FString, Help: "free-form description"},
			{Name: "type", Type: FID, Target: "location_types", Help: "location type code or id (FROZEN once set: fix a wrong type by delete and recreate)"},
			{Name: "parent", Type: FID, Target: "locations", Help: "parent location code or id (for hierarchy)"},
			{Name: "coordinates", Type: FJSON, Help: `geo point as JSON: {"lat":<num>,"lon":<num>}`},
			{Name: "metadata", Type: FJSON, Help: "arbitrary JSON metadata"},
		},
	},
	{
		Name:       "location-type",
		Plural:     "location-types",
		Collection: "location_types",
		OrgScoped:  true,
		KeyColumns: []string{"code", "name", "description"},
		LookupKey:  "code",
		Fields: []Field{
			{Name: "name", Type: FString, Help: "display name"},
			{Name: "code", Type: FString, Help: "stable short code"},
			{Name: "prefix", Type: FString, Help: "1-4 capitals (e.g. BLD) copied into codes generated for locations of this type; must differ from every thing-type prefix; changing it affects future codes only"},
			{Name: "description", Type: FString, Help: "free-form description"},
			{Name: "metadata_schema", Type: FJSON, Help: "JSON Schema that validates locations.metadata for this type (inline JSON, @file, or -)"},
		},
	},
	{
		Name:       "thing-type",
		Plural:     "thing-types",
		Collection: "thing_types",
		OrgScoped:  true,
		KeyColumns: []string{"code", "name", "subject_prefix"},
		LookupKey:  "code",
		Fields: []Field{
			{Name: "name", Type: FString, Help: "display name"},
			{Name: "code", Type: FString, Help: "stable short code"},
			{Name: "prefix", Type: FString, Help: "1-4 capitals (e.g. CA) copied into codes generated for things of this type; must differ from every location-type prefix; changing it affects future codes only"},
			{Name: "description", Type: FString, Help: "free-form description"},
			{Name: "subject_prefix", Type: FString, Help: "subject prefix template; blank means {thing_type_code}.{thing}"},
			{Name: "operations", Type: FIDs, Target: "thing_type_operations", Help: "operation names or ids (comma-separated or repeat flag)"},
			{Name: "metadata_schema", Type: FJSON, Help: "JSON Schema that validates things.metadata for this type (inline JSON, @file, or -)"},
		},
	},
	{
		Name:       "thing-type-operation",
		Plural:     "thing-type-operations",
		Collection: "thing_type_operations",
		OrgScoped:  true,
		KeyColumns: []string{"name", "capability", "subject_suffix"},
		LookupKey:  "name",
		Fields: []Field{
			{Name: "name", Type: FString, Required: true, Help: "operation name (lowercase letters, digits, underscore)"},
			{Name: "capability", Type: FSelect, Values: []string{"publish", "subscribe", "request", "reply"}, Required: true, Help: "NATS capability"},
			{Name: "subject_suffix", Type: FString, Required: true, Help: "subject suffix appended to subject_prefix"},
			{Name: "description", Type: FString, Help: "free-form description"},
		},
	},
	// Every write here is operator-only, and has been since organizations.updateRule
	// and .deleteRule both lost their owner branch. The verbs are left full rather
	// than trimmed because operators use this CLI too -- for a tenant, create,
	// update and delete simply 404 at the rule layer. Delete was the last one an
	// owner could reach: it went because 15 of the 17 relations into organizations
	// are non-cascade and non-required, so PocketBase blanks them instead of
	// deleting the rows, orphaning every thing, location, nats_account and
	// nebula_ca at organization = "".
	{
		Name:       "organization",
		Plural:     "organizations",
		Collection: "organizations",
		OrgScoped:  false,
		KeyColumns: []string{"code", "name", "active", "owner"},
		// `code` is the primary key a human types, and `name` still resolves.
		//
		// The code is the platform's own root identifier -- globally unique,
		// baked into signed account JWTs and into the NATS subject namespace
		// (ADR 0002), and the thing printed on a sticker. It is also what every
		// other coded entity here keys on, so `organization get acme` now reads
		// like `thing get sensor-42`. And it is what a relation column shows,
		// which is the rule this table follows everywhere: the value you SEE is
		// the value you may TYPE.
		//
		// `name` stays accepted because it is equally unique (idx_unique_org_name)
		// and because it is what people say out loud -- dropping it would break
		// `org switch "Warehouse Ops"`, which the docs have always shown. Order
		// matters: an organization whose code is "acme" wins over a different one
		// merely named "acme". Both are unique columns, so a single OR-ed query
		// could match two records and refuse a lookup that is perfectly well
		// defined.
		//
		// The code is optional at the schema level (`WHERE code != ''`), so a row
		// without one still resolves by name and still pulls to a filename.
		LookupKey:     "code",
		AltLookupKeys: []string{"name"},
		Fields: []Field{
			{Name: "name", Type: FString, Required: true, Help: "organization name (must be unique)"},
			// The one GLOBALLY unique identifier in the ecosystem, and the root
			// every other code hangs off -- a thing's code is unique only within
			// its org. Derived from the name on create when omitted; the platform
			// REFUSES a collision rather than inventing a suffix, because an
			// auto-made "acme-2" would reach printed labels and signed account
			// JWTs before anyone noticed it was the wrong tenant.
			//
			// Exposed on update like every other immutable code in this table
			// (things, locations, both type collections): the freeze
			// is a platform rule, so the server answers for it rather than the
			// CLI carrying a create-only concept no other field would use. It
			// is a KeyColumn because an operator needs to READ it -- it is baked
			// into signed JWTs and printed on stickers, so a wrong one is a site
			// visit.
			{Name: "code", Type: FString, Help: "globally unique short code; derived from the name when omitted (IMMUTABLE once set)"},
			{Name: "description", Type: FString, Help: "free-form description"},
			// Means exactly one thing on the platform (hooks/org_active_flag.go):
			// false withdraws the org's NATS account, so every device, agent and
			// browser in the tenant disconnects. Reversible -- no credential is
			// revoked -- and nothing else (console logins, Nebula) is touched.
			{Name: "active", Type: FBool, Help: "false SUSPENDS the organization's NATS account: everything in it disconnects until true again; nothing else changes (operator-only)"},
			{Name: "owner", Type: FID, Required: true, Help: "owning users id"},
			// Flipping this provisions a stream export of the managed subject
			// subtree from the org's NATS account into the operator hub account,
			// remapped to carry the org CODE (it was the id until ADR 0002).
			// Operator-only, like the rest of this collection --
			// organizations.updateRule admits no tenant role.
			{Name: "managed", Type: FBool, Help: "MSP-managed: provisions the helpdesk stream export to the operator hub (operator-only)"},
		},
	},
	{
		Name:       "membership",
		Plural:     "memberships",
		Collection: "memberships",
		OrgScoped:  false,
		KeyColumns: []string{"user", "organization", "role"},
		Fields: []Field{
			{Name: "user", Type: FID, Required: true, Help: "users id"},
			{Name: "organization", Type: FID, Target: "organizations", Required: true, Help: "organization code, name or id"},
			{Name: "role", Type: FSelect, Values: []string{"owner", "admin", "member", "viewer", "dashboard"}, Required: true, Help: "membership role"},
			{Name: "invited_by", Type: FID, Help: "users id of inviter"},
			// The link decides whose creds_file the member can read, so only
			// owner/admin may point it somewhere (platform v0.9.0 closed a member
			// linking itself to a gateway's identity and reading the seed).
			{Name: "nats_user", Type: FID, Target: "nats_users", Help: "NATS username or nats_users id linked to this membership (owner/admin choose it; a member can only keep or clear its own)"},
		},
	},
	{
		Name:       "invite",
		Plural:     "invites",
		Collection: "invites",
		OrgScoped:  true,
		KeyColumns: []string{"email", "role", "expires_at"},
		LookupKey:  "email",
		Fields: []Field{
			{Name: "email", Type: FString, Required: true, Help: "invitee email"},
			{Name: "role", Type: FSelect, Values: []string{"admin", "member", "viewer", "dashboard"}, Required: true, Help: "membership role to grant"},
			{Name: "token", Type: FString, Help: "invite token (auto-generated if blank)"},
			{Name: "expires_at", Type: FString, Help: "RFC 3339 expiry timestamp"},
			{Name: "resend_invite", Type: FBool, Help: "set true to trigger resend"},
			{Name: "invited_by", Type: FID, Help: "users id of inviter (defaults to current user server-side)"},
		},
	},

	// ---- NATS collections ------------------------------------------------

	{
		Name:       "nats-user",
		Plural:     "nats-users",
		Collection: "nats_users",
		OrgScoped:  true,
		KeyColumns: []string{"nats_username", "account_id", "role_id", "active", "bearer_token"},
		LookupKey:  "nats_username",
		Fields: []Field{
			// Nothing signs in as one. Platforms before v0.39.0 require both.
			{Name: "email", Type: FString, Help: "not used; only a platform before v0.39.0 requires it"},
			{Name: "password", Type: FString, Help: "not used; only a platform before v0.39.0 requires it (min 8 chars)"},
			{Name: "nats_username", Type: FString, Required: true, Help: "NATS username"},
			{Name: "description", Type: FString, Help: "free-form description"},
			{Name: "account_id", Type: FID, Target: "nats_accounts", Required: true, Help: "NATS account name or id"},
			{Name: "role_id", Type: FID, Target: "nats_roles", Required: true, Help: "NATS role name or id"},
			{Name: "bearer_token", Type: FBool, Help: "issue as bearer-token user (no signing)"},
			// Device-held keys (pb-nats v0.5.0). device_key is chosen at create
			// and pb-nats refuses any change to it. public_key is write-once on
			// a device_key row: paste what the device's nk printed, for a device
			// with no agent. pb-nats refuses a second key, a revoked key, and a
			// public_key on a platform-held row (use --revoke to replace that).
			{Name: "device_key", Type: FBool, Help: "the device holds the key: no seed or creds_file on the platform (set at create; cannot be changed; not with --bearer-token)"},
			{Name: "public_key", Type: FString, AtFile: true, Help: "the device's public key, from nk -gen user -pubout, inline or @file (device_key identities only; set once)"},
			// Three levers, and the names mislead -- this is pb-nats v0.2.1 and
			// later (internal/sync/manager.go, the OnRecordUpdate handler):
			//
			//   active      the suspend switch, edge-triggered. true->false revokes
			//               the public key and deliberately reissues nothing, so
			//               the identity has no working credential. false->true
			//               mints a JWT issued after the revocation cutoff, which
			//               NATS accepts while every old copy stays dead.
			//   revoke      the "these credentials leaked" button: a NEW key pair,
			//               the OLD public key onto the account's revocation list,
			//               and a working replacement on the same record. The
			//               identity stays active -- this is not a suspend.
			//   regenerate  re-signs a JWT for the SAME seed. A leaked file keeps
			//               working; use revoke for that.
			//
			// active was once inert in pb-nats, which is why this spec used to
			// refuse it. It is not pulled into a workspace (see workspaceOmit in
			// sync.go): the edge is the action, so a stale value re-applied would
			// suspend or un-suspend someone. Owner/admin only (nats_users.updateRule).
			//
			// While the linked Thing is deactivated, the platform refuses
			// active=true, revoke and regenerate on its identity (v0.10.0): each
			// would hand the device a working credential while the Thing still
			// says it is cut off. Reactivating the Thing is the way back.
			{Name: "active", Type: FBool, Help: "false SUSPENDS: revokes the key and issues nothing back; true reactivates with a fresh credential (owner/admin; refused while its Thing is deactivated)"},
			{Name: "revoke", Type: FBool, Help: "set true after a leak: retires the current key (NATS rejects every copy) and issues a working replacement (for a device_key identity, empties the key and the device must enroll a new one); the identity stays active -- use --active=false to suspend (refused while its Thing is deactivated)"},
			{Name: "jwt_expires_at", Type: FString, Help: `credential expiry, RFC 3339 (pass "" to clear = never expires)`},
			// Unioned with the role's. A direction neither grants is signed as
			// deny ">" since pb-nats v0.3.0, not as everything.
			{Name: "publish_permissions", Type: FJSON, Help: "per-user publish allow rules, added to the role's (JSON array of subjects; @file or - accepted)"},
			{Name: "subscribe_permissions", Type: FJSON, Help: "per-user subscribe allow rules, added to the role's (JSON array of subjects)"},
			{Name: "publish_deny_permissions", Type: FJSON, Help: "per-user publish deny rules (JSON array of subjects)"},
			{Name: "subscribe_deny_permissions", Type: FJSON, Help: "per-user subscribe deny rules (JSON array of subjects)"},
			{Name: "regenerate", Type: FBool, Help: "set true to re-sign the credential for the SAME key (does not retire a leaked file -- use --revoke; refused while its Thing is deactivated)"},
		},
	},
	{
		Name:       "nats-role",
		Plural:     "nats-roles",
		Collection: "nats_roles",
		OrgScoped:  true,
		KeyColumns: []string{"name", "is_default", "max_subscriptions", "max_payload"},
		LookupKey:  "name",
		Fields: []Field{
			{Name: "name", Type: FString, Required: true, Help: "role name (unique per org)"},
			{Name: "description", Type: FString, Help: "free-form description"},
			{Name: "is_default", Type: FBool, Help: "use as default role for new NATS users"},
			// Per-user limits. -1 is not "unlimited" on a role: nats-server takes
			// the lower of the user and account limits, so -1 means the account
			// limit applies. An omitted limit is stored as -1, and 0 is refused
			// (platform v0.11.0): NATS reads 0 as zero, so a Subs-0 credential is
			// disconnected as soon as it connects.
			{Name: "max_subscriptions", Type: FInt, Help: "max concurrent subscriptions per user (-1 or omitted = no per-user limit, the account's applies; 0 is refused)"},
			{Name: "max_data", Type: FInt, Help: "data limit per user; nats-server does not enforce it (-1 or omitted; 0 is refused)"},
			{Name: "max_payload", Type: FInt, Help: "max message payload bytes per user (-1 or omitted = no per-user limit, the account's applies; 0 is refused)"},
			{Name: "allow_response", Type: FBool, Help: "allow publishing responses to reply subjects of received requests, even with no publish permissions"},
			{Name: "allow_response_max", Type: FInt, Help: "max responses per request (-1 = unlimited; 0 = 1)"},
			{Name: "allow_response_ttl", Type: FInt, Help: "response permission expiry in seconds (0 = no expiration)"},
			// pb-nats v0.3.0: a direction that neither the role nor the user grants
			// is signed as deny ">" -- NOTHING. It used to be everything.
			{Name: "publish_permissions", Type: FJSON, Help: `publish allow rules, JSON array of subjects (@file or - accepted); empty grants NOTHING -- use [">"] for everything`},
			{Name: "subscribe_permissions", Type: FJSON, Help: `subscribe allow rules, JSON array of subjects; empty grants NOTHING -- a role that sends requests needs "_INBOX.>"`},
			{Name: "publish_deny_permissions", Type: FJSON, Help: "publish deny rules (JSON)"},
			{Name: "subscribe_deny_permissions", Type: FJSON, Help: "subscribe deny rules (JSON)"},
		},
	},
	{
		Name:       "nats-account",
		Plural:     "nats-accounts",
		Collection: "nats_accounts",
		OrgScoped:  true,
		Verbs:      []string{"ls", "get", "update", "edit"},
		KeyColumns: []string{"name", "max_connections", "max_subscriptions", "max_payload"},
		LookupKey:  "name",
		Fields: []Field{
			{Name: "name", Type: FString, Help: "account name"},
			{Name: "description", Type: FString, Help: "free-form description"},
			// These go into the signed account JWT, where 0 means none, so the
			// platform refuses 0 on the first four (v0.11.0). On the JetStream
			// pair 0 is allowed and means JetStream off for the whole account.
			{Name: "max_connections", Type: FInt, Help: "max concurrent connections (-1 = unlimited; 0 is refused; operator-only)"},
			{Name: "max_subscriptions", Type: FInt, Help: "max concurrent subscriptions (-1 = unlimited; 0 is refused; operator-only)"},
			{Name: "max_data", Type: FInt, Help: "data limit; nats-server does not enforce it (-1 = unlimited; 0 is refused; operator-only)"},
			{Name: "max_payload", Type: FInt, Help: "max message payload bytes (-1 = unlimited; 0 is refused; operator-only)"},
			{Name: "max_jetstream_disk_storage", Type: FInt, Help: "JS disk quota in bytes (-1 = unlimited; 0 = JetStream OFF for the account; operator-only)"},
			{Name: "max_jetstream_memory_storage", Type: FInt, Help: "JS memory quota in bytes (-1 = unlimited; 0 = JetStream OFF for the account; operator-only)"},
			// The key triggers (rotate_keys / add_signing_key / remove_signing_key)
			// are NOT flags here. nats_accounts.updateRule is operator-only --
			// the record mixes tenant-triggerable fields with the account limits
			// and the signed JWT -- so an owner/admin PATCH of any field on this
			// collection 404s. The three legitimate key operations live behind
			// `stone nats account-keys` (POST /api/org/nats-account/keys).
		},
	},
	{
		Name:       "nats-import",
		Plural:     "nats-imports",
		Collection: "nats_account_imports",
		OrgScoped:  true,
		KeyColumns: []string{"name", "type", "subject", "local_subject"},
		LookupKey:  "name",
		Fields: []Field{
			{Name: "account_id", Type: FID, Target: "nats_accounts", Required: true, Help: "local NATS account name or id"},
			{Name: "name", Type: FString, Required: true, Help: "import name"},
			{Name: "subject", Type: FString, Required: true, Help: "remote subject to import"},
			{Name: "account", Type: FString, Required: true, Help: "remote account public key"},
			{Name: "type", Type: FSelect, Values: []string{"stream", "service"}, Required: true, Help: "import kind"},
			{Name: "token", Type: FString, Help: "activation token (required for private exports)"},
			{Name: "local_subject", Type: FString, Help: "local subject mapping"},
			{Name: "share", Type: FBool, Help: "share account info with the exporting account"},
			{Name: "allow_trace", Type: FBool, Help: "allow distributed tracing for this import"},
			{Name: "description", Type: FString, Help: "free-form description"},
		},
	},
	{
		Name:       "nats-export",
		Plural:     "nats-exports",
		Collection: "nats_account_exports",
		OrgScoped:  true,
		KeyColumns: []string{"name", "type", "subject", "token_req"},
		LookupKey:  "name",
		Fields: []Field{
			{Name: "account_id", Type: FID, Target: "nats_accounts", Required: true, Help: "local NATS account name or id"},
			{Name: "name", Type: FString, Required: true, Help: "export name"},
			{Name: "subject", Type: FString, Required: true, Help: "subject to expose"},
			{Name: "type", Type: FSelect, Values: []string{"stream", "service"}, Required: true, Help: "export kind"},
			{Name: "token_req", Type: FBool, Help: "require activation tokens from importing accounts"},
			// The grant for a token_req export (pb-nats): the platform signs the
			// activation token for each listed account that imports it, so nobody
			// pastes one. Removing a key revokes it; pb-nats records the cutoff in
			// `revocations`, which is server-derived and not a flag.
			{Name: "allowed_importers", Type: FJSON, Help: `account public keys allowed to import a token_req export, e.g. ["ABC..."]; removing one revokes it`},
			{Name: "response_type", Type: FSelect, Values: []string{"Singleton", "Stream", "Chunked"}, Help: "response type (service exports only)"},
			{Name: "response_threshold", Type: FInt, Help: "response threshold in ns (service exports only)"},
			{Name: "account_token_position", Type: FInt, Help: "wildcard position bound by the activation token"},
			{Name: "advertise", Type: FBool, Help: "advertise this export to the registry"},
			{Name: "allow_trace", Type: FBool, Help: "allow distributed tracing for this export"},
			{Name: "description", Type: FString, Help: "free-form description"},
		},
	},

	// ---- Nebula collections ----------------------------------------------

	{
		Name:       "nebula-network",
		Plural:     "nebula-networks",
		Collection: "nebula_networks",
		OrgScoped:  true,
		KeyColumns: []string{"name", "cidr_range", "ca_id"},
		LookupKey:  "name",
		Fields: []Field{
			{Name: "name", Type: FString, Required: true, Help: "network name"},
			{Name: "description", Type: FString, Help: "free-form description"},
			{Name: "cidr_range", Type: FString, Required: true, Help: "CIDR e.g. 192.168.100.0/24 (fixed once created: the platform refuses a change)"},
			{Name: "ca_id", Type: FID, Target: "nebula_ca", Required: true, Help: "Nebula CA name or id"},
		},
	},
	{
		Name:       "nebula-host",
		Plural:     "nebula-hosts",
		Collection: "nebula_hosts",
		OrgScoped:  true,
		KeyColumns: []string{"hostname", "overlay_ip", "network_id", "is_lighthouse", "is_relay", "active"},
		LookupKey:  "hostname",
		Fields: []Field{
			// Nothing signs in as one. Platforms before v0.39.0 require both.
			{Name: "email", Type: FString, Help: "not used; only a platform before v0.39.0 requires it"},
			{Name: "password", Type: FString, Help: "not used; only a platform before v0.39.0 requires it (min 8 chars)"},
			{Name: "hostname", Type: FString, Required: true, Help: "host hostname (unique)"},
			{Name: "overlay_ip", Type: FString, Required: true, Help: "Nebula overlay IP within the network's CIDR"},
			{Name: "network_id", Type: FID, Target: "nebula_networks", Required: true, Help: "Nebula network name or id"},
			{Name: "groups", Type: FJSON, Help: "Nebula firewall groups (JSON array)"},
			{Name: "is_lighthouse", Type: FBool, Help: "whether this host is a lighthouse"},
			{Name: "is_relay", Type: FBool, Help: "forward traffic for peers that cannot reach each other directly (needs --public-host-port)"},
			{Name: "public_host_port", Type: FString, Help: "public address:port; required for a lighthouse AND for a relay"},
			// The rest of this host's static_host_map entry, which every peer
			// carries: a dual-stack lighthouse, or one on two internet paths.
			{Name: "additional_host_ports", Type: FJSON, Help: `further host:port addresses peers dial, beyond --public-host-port, e.g. ["[2001:db8::1]:4242"] (max 8; port 0 refused)`},
			{Name: "firewall_outbound", Type: FJSON, Help: "outbound firewall rules (JSON)"},
			{Name: "firewall_inbound", Type: FJSON, Help: "inbound firewall rules (JSON)"},

			// Gateway routing: two halves on two DIFFERENT hosts, and neither
			// derives the other. unsafe_networks is signed INTO the gateway's
			// certificate -- Nebula authorizes routing on the certificate, not
			// on config -- so setting it re-issues, and the change is inert
			// until that host picks the new certificate up.
			{Name: "unsafe_networks", Type: FJSON, Help: `subnets THIS host routes to, e.g. ["192.168.1.0/24"] (signed into the certificate)`},
			{Name: "unsafe_routes", Type: FJSON, Help: `subnets reached THROUGH another host, e.g. [{"route":"192.168.1.0/24","via":"10.0.0.7"}]`},

			// Underlay, not overlay -- which is why IPv6 is accepted here and
			// nowhere else in the platform.
			{Name: "preferred_ranges", Type: FJSON, Help: `underlay prefixes to favour when a peer has several addresses, e.g. ["192.168.1.0/24"]`},

			// What this host REPORTS about itself to the lighthouses, for any
			// host rather than only a lighthouse. pb-nebula validates both
			// strictly: Nebula refuses to start on an entry it cannot parse or
			// resolve, so a typo here costs the host its next restart.
			{Name: "advertise_addrs", Type: FJSON, Help: `extra host:port addresses this host reports, e.g. behind 1:1 NAT ["203.0.113.5:0"] (port 0 = the listening port; max 8)`},
			{Name: "local_allow_list", Type: FJSON, Help: `which own addresses this host reports, in Nebula's format, e.g. {"interfaces":{"docker.*":false},"10.0.0.0/8":true}`},

			{Name: "mtu", Type: FInt, Help: "MTU override; 0 inherits the default"},
			{Name: "tun_device", Type: FString, Help: "tun interface name override; empty inherits the default"},

			{Name: "validity_years", Type: FInt, Help: "certificate validity in years"},
			// Device-held keys (pb-nebula v0.8.0): as for nats-user. No key
			// reset: Nebula revokes certificates, never keys, so a leaked device
			// key means deactivate this host and attach a new one.
			{Name: "device_key", Type: FBool, Help: "the device holds the key: no private key on the platform (set at create; cannot be changed)"},
			{Name: "public_key", Type: FString, AtFile: true, Help: "the device's NEBULA X25519 PUBLIC KEY PEM, or @host.pub from nebula-cert keygen (device_key hosts only; set once)"},
			{Name: "active", Type: FBool, Help: "whether the host is active; clearing it BLOCKLISTS the certificate across the CA (true is refused while its Thing is deactivated)"},

			// An action field, not state: pb-nebula re-issues on the false ->
			// true edge and resets it in the same save, so it never reads back.
			// Exposed because it is the fix for a host whose certificate no
			// longer matches its network (pb-nebula logs each one at start-up).
			//
			// Refused on an inactive host (pb-nebula v0.3.3): the blocklist is
			// built from the stored certificate, so re-issuing would un-revoke the
			// one the device still holds. Refused too while the host's Thing is
			// deactivated (platform v0.10.0).
			{Name: "renew", Type: FBool, Help: "re-issue this host's certificate now (resets itself; redeploy the config afterwards); refused on an inactive host or while its Thing is deactivated"},
		},
	},
	{
		Name:       "nebula-ca",
		Plural:     "nebula-cas",
		Collection: "nebula_ca",
		OrgScoped:  true,
		Verbs:      []string{"ls", "get", "update", "edit"},
		KeyColumns: []string{"name", "curve", "validity_years", "expires_at"},
		LookupKey:  "name",
		Fields: []Field{
			{Name: "name", Type: FString, Help: "CA name"},
			{Name: "validity_years", Type: FInt, Help: "CA cert validity in years (operator-only)"},
			{Name: "curve", Type: FString, Help: "elliptic curve, e.g. P256 (operator-only)"},

			// There is still no `rotate_keys` here, and there never was a field
			// by that name -- the flag that used to exist did nothing at all,
			// because PocketBase silently drops writes to fields a collection
			// does not have and so reported success every time.
			//
			// pb-nebula v0.3.0 DID add a real rotation trigger, `rotate`. It is
			// deliberately not a flag either, for the reason the nats-account
			// key triggers are not: nebula_ca.updateRule is operator-only, so a
			// tenant PATCH 404s, and the three steps live behind
			// `stone nebula ca-rotate` instead. The same goes for the material
			// rotation produces -- next_certificate, previous_certificate,
			// rotated_at -- which is server-generated and readable via `get`.
			// routeOnlyFields in schema_drift_test.go is what holds that line.
		},
	},

	// ---- Activity feed ---------------------------------------------------

	// The platform's tenant-facing record of who changed what (platform v0.8.0).
	// Read-only here because it is read-only everywhere: all three write rules
	// are nil, so the collection cannot be forged or rewritten through the API
	// at all -- not by a tenant, not by an operator. Offering create or delete
	// would build commands whose only possible outcome is a 404.
	//
	// It is deliberately NOT audit_logs, which stays operator-only, carries full
	// before/after snapshots and has no organization column. This one records
	// the actor, the action, the record and a label for each, and no values.
	//
	// The feed covers the five tenant collections whose reads are org-scoped with
	// no role branch -- things, locations and the three type collections -- so
	// what shows up here is a subset of what `ls` on those entities shows. The
	// platform will not widen it without an authorization review, so neither
	// should this spec by, say, adding a resource column the platform never
	// writes.
	//
	// DefaultSort exists for this entity: a feed listed in insertion order is a
	// feed nobody can read. `--sort` still overrides.
	{
		Name:        "activity",
		Plural:      "activities",
		Collection:  "activity",
		OrgScoped:   true,
		Verbs:       []string{"ls", "get"},
		KeyColumns:  []string{"created", "actor_label", "action", "resource", "resource_label"},
		DefaultSort: "-created",
		// No Fields: nothing here is writable, and a flag for a field no rule
		// admits is exactly the silent no-op schema_drift_test.go exists to stop.
	},
}

// resolveOutput returns the effective output format for typed CRUD commands.
func resolveOutput() string {
	if flagOutput != "" {
		return flagOutput
	}
	g, _ := ctx.LoadGlobal()
	if g.Output != "" {
		return g.Output
	}
	return "table"
}

// registerCRUD wires ls/get/create/update/delete/edit for a single entity.
func registerCRUD(spec EntitySpec) {
	// "Manage" would be a lie on an entity with no write verb, and the entity
	// list in `stone --help` is where someone decides what is possible.
	short := fmt.Sprintf("Manage %s records", spec.Plural)
	if !spec.hasVerb("create") && !spec.hasVerb("update") && !spec.hasVerb("delete") {
		short = fmt.Sprintf("Read %s records", spec.Plural)
	}
	root := &cobra.Command{
		Use:     spec.Name,
		Aliases: spec.aliases(),
		Short:   short,
	}
	if spec.hasVerb("ls") {
		root.AddCommand(buildLsCmd(spec))
	}
	if spec.hasVerb("get") {
		root.AddCommand(buildGetCmd(spec))
	}
	if spec.hasVerb("create") {
		root.AddCommand(buildCreateCmd(spec))
	}
	if spec.hasVerb("update") {
		root.AddCommand(buildUpdateCmd(spec))
	}
	if spec.hasVerb("delete") {
		root.AddCommand(buildDeleteCmd(spec))
	}
	if spec.hasVerb("edit") {
		root.AddCommand(buildEditCmd(spec))
	}
	// Non-CRUD subcommands an entity happens to have -- see extraCommands in
	// thing.go. Kept out of EntitySpec because a spec describes a collection's
	// fields, and these describe a platform route that only resembles one.
	root.AddCommand(extraCommands[spec.Name]...)
	rootCmd.AddCommand(root)
}

func buildLsCmd(spec EntitySpec) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   fmt.Sprintf("List %s", spec.Plural),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := ctx.Active(flagContext)
			if err != nil {
				return err
			}
			client := newPBClient(c)
			sort, _ := cmd.Flags().GetString("sort")
			if sort == "" {
				sort = spec.DefaultSort
			}
			fields, _ := cmd.Flags().GetString("fields")
			opts := pb.ListOptions{Sort: sort, Fields: fields}
			extraFilter, _ := cmd.Flags().GetString("filter")
			opts.Filter = composeOrgFilter(spec, c.CurrentOrganization, extraFilter)

			cols := append([]string{"id"}, spec.KeyColumns...)
			if fields != "" {
				cols = splitFields(fields)
			}

			// Relation columns are asked for by name so they can be printed as
			// codes rather than ids -- but only for a human reading a table.
			// json and yaml are the scripting surface and get exactly what the
			// server sends, so they are not even asked to expand. See
			// relations.go.
			out := resolveOutput()
			var relCols []string
			if out != "json" && out != "yaml" {
				if relCols = relationColumns(spec, cols); len(relCols) > 0 {
					opts.Expand = strings.Join(relCols, ",")
					opts.Fields = withExpandField(fields)
				}
			}

			// --limit is a single page rather than a truncated ListAll: the
			// point is to stop asking the server for 40,000 things when you
			// wanted the newest ten, so it has to reach the query, not the
			// printer. Pair it with --sort (activity sorts newest-first on its
			// own) or "the first n" means whatever order the server used.
			var items []pb.Record
			if limit, _ := cmd.Flags().GetInt("limit"); limit > 0 {
				page := opts
				page.PerPage = limit
				page.Page = 1
				lr, lerr := client.List(spec.Collection, page)
				if lerr != nil {
					return lerr
				}
				items = lr.Items
			} else {
				items, err = client.ListAll(spec.Collection, opts)
				if err != nil {
					return err
				}
			}

			resolveRelationColumns(items, relCols)
			return pb.PrintList(os.Stdout, items, cols, out)
		},
	}
	cmd.Flags().String("filter", "", "extra PocketBase filter expression to AND with the org filter")
	cmd.Flags().String("sort", "", `PocketBase sort expression, e.g. "-updated" or "name"`)
	cmd.Flags().String("fields", "", "comma-separated fields to return (server-side projection); table columns follow it")
	cmd.Flags().Int("limit", 0, "return at most n records (one page; 0 = every record)")
	return cmd
}

func buildGetCmd(spec EntitySpec) *cobra.Command {
	cmd := &cobra.Command{
		Use:     idArgUse(spec, "get"),
		Aliases: []string{"show"},
		Short:   fmt.Sprintf("Get a single %s", spec.Name),
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := ctx.Active(flagContext)
			if err != nil {
				return err
			}
			client := newPBClient(c)
			id, err := resolveRecordID(client, spec, c.CurrentOrganization, args[0])
			if err != nil {
				return err
			}
			fields, _ := cmd.Flags().GetString("fields")

			// Same split as `ls`: a human reads codes, a script reads the
			// record the server sent. `edit` deliberately shares neither path --
			// it fetches raw, because what it opens in $EDITOR is PATCHed back
			// and a code in a relation field would be written as one.
			out := resolveOutput()
			gopts := pb.GetOptions{Fields: fields}
			var relCols []string
			if out != "json" && out != "yaml" {
				if relCols = relationColumnsForFields(spec, fields); len(relCols) > 0 {
					gopts.Expand = strings.Join(relCols, ",")
					gopts.Fields = withExpandField(fields)
				}
			}

			r, err := client.Get(spec.Collection, id, gopts)
			if err != nil {
				return err
			}
			resolveRelationColumns([]pb.Record{r}, relCols)
			return pb.PrintRecord(os.Stdout, r, out)
		},
	}
	cmd.Flags().String("fields", "", "comma-separated fields to return (server-side projection)")
	return cmd
}

// idArgUse renders the Use string for verbs taking a positional record arg.
func idArgUse(spec EntitySpec, verb string) string {
	keys := spec.lookupKeys()
	if len(keys) == 0 {
		return verb + " <id>"
	}
	return fmt.Sprintf("%s <id|%s>", verb, strings.Join(keys, "|"))
}

// lookupKeys returns the record fields accepted in place of an id, in the order
// they are tried: the primary LookupKey first, then any alternates.
func (s EntitySpec) lookupKeys() []string {
	if s.LookupKey == "" {
		return nil
	}
	return append([]string{s.LookupKey}, s.AltLookupKeys...)
}

// keyFilter is the PocketBase filter matching one lookup key against arg.
//
// A code is matched IGNORING CASE, and nothing else is. The platform's unique
// indexes on code are COLLATE NOCASE (ADR 0003 in platform-docs), so `cam-1`
// and `CAM-1` cannot both exist in one organization, and a case-folded match
// can never find two records where an exact one would have found one. That makes
// `stone thing get ca-9kd-4px` find `CA-9KD-4PX` safely, which is what a
// person typing a generated code expects. Names are left exact: nothing makes
// them case-unique, so folding them could turn one match into two.
func keyFilter(key, arg string) string {
	if key == "code" {
		return fmt.Sprintf(`code:lower="%s"`, escapePBString(strings.ToLower(arg)))
	}
	return fmt.Sprintf(`%s="%s"`, key, escapePBString(arg))
}

// resolveRecordID resolves a positional <id|key> argument to a record id.
// Id-shaped args are tried as ids first; anything else — or an id-shaped arg
// that doesn't resolve — is matched against the spec's lookup keys in order
// (exactly, except that a code ignores case: see keyFilter), scoped to the
// current organization for org-scoped collections.
//
// Trying the keys IN ORDER rather than OR-ing them into one filter is what makes
// `organization` unambiguous. Both its `code` and its `name` are unique columns,
// so one query matching both could return two different records and the CLI
// would have to refuse a lookup that is perfectly well defined. First key to
// match exactly one record wins, and the primary key is first.
func resolveRecordID(client *pb.Client, spec EntitySpec, orgID, arg string) (string, error) {
	keys := spec.lookupKeys()

	idShaped := pocketbaseIDRE.MatchString(arg)
	if idShaped {
		if _, err := client.Get(spec.Collection, arg, pb.GetOptions{Fields: "id"}); err == nil {
			return arg, nil
		} else if len(keys) == 0 {
			return "", fmt.Errorf("%s id %q not accessible: %w", spec.Name, arg, err)
		}
	}
	if len(keys) == 0 {
		return "", fmt.Errorf("%s takes a 15-char PocketBase id, got %q", spec.Name, arg)
	}

	for _, key := range keys {
		filter := composeOrgFilter(spec, orgID, keyFilter(key, arg))
		items, err := client.ListAll(spec.Collection, pb.ListOptions{Filter: filter, Fields: "id"})
		if err != nil {
			return "", err
		}
		switch len(items) {
		case 0:
			continue // try the next key
		case 1:
			id, _ := items[0]["id"].(string)
			return id, nil
		default:
			ids := make([]string, 0, len(items))
			for _, it := range items {
				if id, ok := it["id"].(string); ok {
					ids = append(ids, id)
				}
			}
			return "", fmt.Errorf("multiple %s match %s %q (%s); use the id", spec.Plural, key, arg, strings.Join(ids, ", "))
		}
	}

	what := strings.Join(keys, " or ")
	if idShaped {
		return "", fmt.Errorf("no %s with id or %s %q", spec.Name, what, arg)
	}
	return "", fmt.Errorf("no %s with %s %q", spec.Name, what, arg)
}

// splitFields turns a --fields value into table column names.
func splitFields(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func buildCreateCmd(spec EntitySpec) *cobra.Command {
	pwField := spec.field("password")
	hasPassword := pwField != nil
	cmd := &cobra.Command{
		Use:   "create",
		Short: fmt.Sprintf("Create a %s", spec.Name),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := ctx.Active(flagContext)
			if err != nil {
				return err
			}
			var generatedPW string
			if hasPassword {
				rnd, _ := cmd.Flags().GetBool("random-password")
				pwSet := cmd.Flags().Changed("password")
				if pwField.Required && !rnd && !pwSet {
					return errors.New("must pass --password or --random-password")
				}
				if rnd && pwSet {
					return errors.New("cannot pass both --password and --random-password")
				}
				if rnd {
					pw, err := generatePassword()
					if err != nil {
						return fmt.Errorf("generate password: %w", err)
					}
					if err := cmd.Flags().Set("password", pw); err != nil {
						return err
					}
					generatedPW = pw
				}
			}
			data, err := collectFields(cmd, spec, true)
			if err != nil {
				return err
			}
			if spec.OrgScoped {
				if c.CurrentOrganization == "" {
					return errors.New("no current organization. run: stone org switch <code|name|id>")
				}
				if _, ok := data["organization"]; !ok {
					data["organization"] = c.CurrentOrganization
				}
			}
			client := newPBClient(c)
			if err := resolveRelationFlags(client, spec, c.CurrentOrganization, data); err != nil {
				return err
			}
			r, err := client.Create(spec.Collection, data)
			if err != nil {
				return err
			}
			if generatedPW != "" {
				fmt.Fprintf(os.Stderr, "generated password: %s\n", generatedPW)
			}
			return pb.PrintRecord(os.Stdout, r, resolveOutput())
		},
	}
	addFieldFlags(cmd, spec, true)
	if hasPassword {
		cmd.Flags().Bool("random-password", false, "generate a strong random password and print it to stderr (mutually exclusive with --password)")
		// addFieldFlags marked --password as Cobra-required from the spec.
		// Now that --random-password is an alternative, do that check in RunE.
		if pf := cmd.Flag("password"); pf != nil {
			delete(pf.Annotations, cobra.BashCompOneRequiredFlag)
		}
	}
	return cmd
}

func buildUpdateCmd(spec EntitySpec) *cobra.Command {
	cmd := &cobra.Command{
		Use:   idArgUse(spec, "update"),
		Short: fmt.Sprintf("Update a %s", spec.Name),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := ctx.Active(flagContext)
			if err != nil {
				return err
			}
			data, err := collectFields(cmd, spec, false)
			if err != nil {
				return err
			}
			if len(data) == 0 {
				return errors.New("no fields to update; pass at least one flag")
			}
			client := newPBClient(c)
			id, err := resolveRecordID(client, spec, c.CurrentOrganization, args[0])
			if err != nil {
				return err
			}
			if err := resolveRelationFlags(client, spec, c.CurrentOrganization, data); err != nil {
				return err
			}
			r, err := client.Update(spec.Collection, id, data)
			if err != nil {
				return err
			}
			return pb.PrintRecord(os.Stdout, r, resolveOutput())
		},
	}
	addFieldFlags(cmd, spec, false)
	return cmd
}

func buildDeleteCmd(spec EntitySpec) *cobra.Command {
	cmd := &cobra.Command{
		Use:     idArgUse(spec, "delete"),
		Aliases: []string{"rm"},
		Short:   fmt.Sprintf("Delete a %s", spec.Name),
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := ctx.Active(flagContext)
			if err != nil {
				return err
			}
			client := newPBClient(c)
			id, err := resolveRecordID(client, spec, c.CurrentOrganization, args[0])
			if err != nil {
				return err
			}
			label := args[0]
			if id != args[0] {
				label = fmt.Sprintf("%s (%s)", args[0], id)
			}
			yes, _ := cmd.Flags().GetBool("yes")
			if !yes {
				fmt.Fprintf(os.Stderr, "delete %s %s? [y/N] ", spec.Name, label)
				r := bufio.NewReader(os.Stdin)
				line, _ := r.ReadString('\n')
				if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "y") {
					return errors.New("aborted")
				}
			}
			if err := client.Delete(spec.Collection, id); err != nil {
				return err
			}
			fmt.Printf("deleted %s %s\n", spec.Name, label)
			return nil
		},
	}
	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")
	return cmd
}

func buildEditCmd(spec EntitySpec) *cobra.Command {
	return &cobra.Command{
		Use:   idArgUse(spec, "edit"),
		Short: fmt.Sprintf("Open a %s in $EDITOR (YAML) and apply on save", spec.Name),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := ctx.Active(flagContext)
			if err != nil {
				return err
			}
			client := newPBClient(c)
			id, err := resolveRecordID(client, spec, c.CurrentOrganization, args[0])
			if err != nil {
				return err
			}
			cur, err := client.Get(spec.Collection, id)
			if err != nil {
				return err
			}
			pb.Strip(cur)
			tmpf, err := os.CreateTemp("", fmt.Sprintf("stone-%s-*.yaml", spec.Name))
			if err != nil {
				return err
			}
			tmp := tmpf.Name()
			defer os.Remove(tmp)
			data, err := yaml.Marshal(cur)
			if err != nil {
				return err
			}
			// Compare against what the editor was given, parsed the same
			// way as what comes back, so an untouched value compares equal.
			opened := pb.Record{}
			if err := yaml.Unmarshal(data, &opened); err != nil {
				return err
			}
			if _, err := tmpf.Write(data); err != nil {
				tmpf.Close()
				return err
			}
			tmpf.Close()
			if err := openEditor(tmp); err != nil {
				return err
			}
			updated, err := pb.UnmarshalFile(tmp)
			if err != nil {
				return err
			}
			patch := editPatch(opened, updated)
			if len(patch) == 0 {
				fmt.Fprintln(os.Stderr, "edit: no changes")
				return nil
			}
			r, err := client.Update(spec.Collection, id, patch)
			if err != nil {
				return err
			}
			return pb.PrintRecord(os.Stdout, r, resolveOutput())
		},
	}
}

// editPatch returns only the keys of edited whose value differs from opened,
// the record the editor was given. A key the user did not touch is not sent.
//
// edit used to PATCH the whole file back. The file is a copy taken when the
// editor opened, so every untouched field was a stale value racing the
// server. A re-issue in that window (a renewal sweep, a CA rotation, another
// admin) had its nebula_hosts.revoked_certificates entry overwritten, and the
// next config regeneration dropped that certificate from every peer's
// pki.blocklist. The same applied to `active` on every entity.
//
// A deleted key is not sent either, as before: deleting a line is not a way
// to clear a field. Write it as null or empty instead. id is never sent; the
// URL carries it.
func editPatch(opened, edited pb.Record) pb.Record {
	patch := pb.Record{}
	for k, v := range edited {
		if k == "id" {
			continue
		}
		if old, ok := opened[k]; ok && reflect.DeepEqual(old, v) {
			continue
		}
		patch[k] = v
	}
	return patch
}

func addFieldFlags(cmd *cobra.Command, spec EntitySpec, requireRequired bool) {
	for _, f := range spec.Fields {
		switch f.Type {
		case FString, FID, FSelect, FJSON:
			cmd.Flags().String(f.flagName(), "", f.Help)
		case FInt:
			cmd.Flags().Int(f.flagName(), 0, f.Help)
		case FBool:
			cmd.Flags().Bool(f.flagName(), false, f.Help)
		case FIDs, FMSelect:
			cmd.Flags().StringSlice(f.flagName(), nil, f.Help)
		}
		if requireRequired && f.Required {
			_ = cmd.MarkFlagRequired(f.flagName())
		}
	}
}

func collectFields(cmd *cobra.Command, spec EntitySpec, forCreate bool) (pb.Record, error) {
	out := pb.Record{}
	for _, f := range spec.Fields {
		name := f.flagName()
		if !forCreate && !cmd.Flags().Changed(name) {
			continue
		}
		switch f.Type {
		case FString:
			v, _ := cmd.Flags().GetString(name)
			if f.AtFile {
				var err error
				if v, err = readAtFile(v); err != nil {
					return nil, fmt.Errorf("--%s: %w", name, err)
				}
			}
			if forCreate && f.Required && v == "" {
				return nil, fmt.Errorf("--%s is required", name)
			}
			if v != "" || cmd.Flags().Changed(name) {
				out[f.Name] = v
			}
		case FID:
			v, _ := cmd.Flags().GetString(name)
			if forCreate && f.Required && v == "" {
				return nil, fmt.Errorf("--%s is required", name)
			}
			if v != "" || cmd.Flags().Changed(name) {
				out[f.Name] = v
			}
		case FSelect:
			v, _ := cmd.Flags().GetString(name)
			if forCreate && f.Required && v == "" {
				return nil, fmt.Errorf("--%s is required (one of: %s)", name, strings.Join(f.Values, ", "))
			}
			if v != "" {
				if !containsString(f.Values, v) {
					return nil, fmt.Errorf("--%s must be one of: %s", name, strings.Join(f.Values, ", "))
				}
				out[f.Name] = v
			}
		case FInt:
			if cmd.Flags().Changed(name) {
				v, _ := cmd.Flags().GetInt(name)
				out[f.Name] = v
			}
		case FBool:
			if cmd.Flags().Changed(name) {
				v, _ := cmd.Flags().GetBool(name)
				out[f.Name] = v
			}
		case FIDs:
			if cmd.Flags().Changed(name) {
				v, _ := cmd.Flags().GetStringSlice(name)
				out[f.Name] = v
			}
		case FMSelect:
			if cmd.Flags().Changed(name) {
				v, _ := cmd.Flags().GetStringSlice(name)
				for _, item := range v {
					if !containsString(f.Values, item) {
						return nil, fmt.Errorf("--%s value %q is not one of: %s", name, item, strings.Join(f.Values, ", "))
					}
				}
				out[f.Name] = v
			}
		case FJSON:
			v, _ := cmd.Flags().GetString(name)
			if v == "" {
				if forCreate && f.Required {
					return nil, fmt.Errorf("--%s is required", name)
				}
				if !cmd.Flags().Changed(name) {
					continue
				}
			}
			parsed, err := readJSONValue(v)
			if err != nil {
				return nil, fmt.Errorf("--%s: %w", name, err)
			}
			out[f.Name] = parsed
		}
	}
	return out, nil
}

// readAtFile returns the contents of path for "@path", trimmed, and v itself
// otherwise.
func readAtFile(v string) (string, error) {
	if !strings.HasPrefix(v, "@") {
		return v, nil
	}
	b, err := os.ReadFile(v[1:])
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// readJSONValue accepts:
//   - "@path" → read file as JSON
//   - "-"     → read stdin as JSON
//   - inline  → parse as JSON
//   - ""      → returns nil (caller decided to include the field)
func readJSONValue(v string) (any, error) {
	var raw []byte
	switch {
	case v == "":
		return nil, nil
	case v == "-":
		b, err := readAll(os.Stdin)
		if err != nil {
			return nil, err
		}
		raw = b
	case strings.HasPrefix(v, "@"):
		b, err := os.ReadFile(v[1:])
		if err != nil {
			return nil, err
		}
		raw = b
	default:
		raw = []byte(v)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	return out, nil
}

func readAll(f *os.File) ([]byte, error) {
	const max = 32 * 1024 * 1024
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for len(buf) < max {
		n, err := f.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return nil, err
		}
	}
	return buf, nil
}

func containsString(haystack []string, needle string) bool {
	for _, h := range haystack {
		if h == needle {
			return true
		}
	}
	return false
}

func composeOrgFilter(spec EntitySpec, orgID, extra string) string {
	parts := []string{}
	if spec.OrgScoped && orgID != "" {
		parts = append(parts, fmt.Sprintf(`organization="%s"`, orgID))
	}
	if extra != "" {
		parts = append(parts, "("+extra+")")
	}
	return strings.Join(parts, " && ")
}

func openEditor(path string) error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		if runtime.GOOS == "windows" {
			editor = "notepad"
		} else {
			editor = "vi"
		}
	}
	// Allow editors like "code --wait" by splitting on whitespace.
	parts := strings.Fields(editor)
	parts = append(parts, path)
	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// init registers CRUD commands for every entity spec.
func init() {
	for _, s := range entitySpecs {
		registerCRUD(s)
	}
}
