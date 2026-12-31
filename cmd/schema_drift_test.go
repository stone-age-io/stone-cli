package cmd

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

// The CLI's field table is hand-maintained rather than generated from the
// platform's schema.json, and README/docs both say so. What neither said is how
// you would find out it had fallen behind: PocketBase silently discards writes
// to fields a collection does not have, so a flag for a field the platform
// removed keeps reporting success and doing nothing. That has already happened
// once here -- `nebula-ca --rotate-keys` existed for a while against a
// collection with no such field (see the comment on the nebula-ca spec).
//
// So this test compares the table against a vendored copy of the platform's
// schema. Vendored, not fetched: the drift being guarded against is exactly the
// kind you want to see in a diff and approve. Refresh it with
//
//	scripts/vendor-schema.sh [platform-checkout]
//
// and read cmd/testdata/schema-source.txt for which platform version it came
// from.
//
// The script asks a live server rather than copying the platform's schema.json,
// for two reasons. A hand copy went stale: this file once held platform v0.11
// while the platform shipped v0.18, and every test here passed on the old data.
// And schema.json does not declare the fields pb-nats and pb-nebula add to their
// own collections at boot, so a copy of it could never show them: a flag for one
// had to be taken on trust, and a field the CLI lacked went unseen.

const (
	vendoredSchema = "testdata/schema.json"
	refreshHint    = "if the platform changed, refresh with: scripts/vendor-schema.sh"
)

type schemaCollection struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	UpdateRule *string `json:"updateRule"` // nil = superuser only
	Fields     []struct {
		Name         string `json:"name"`
		Type         string `json:"type"`
		System       bool   `json:"system"`
		CollectionID string `json:"collectionId"` // relation fields: the target collection's id
	} `json:"fields"`
}

// A relation flag's Target must be the collection the platform says the field
// points at, and every relation to a collection the CLI models must have one.
// A wrong Target looks a key up in the wrong collection and fails with "no ...
// with code"; a missing one quietly leaves the flag id-only.
func TestRelationTargetsMatchThePlatformSchema(t *testing.T) {
	schema := loadVendoredSchema(t)
	nameByID := map[string]string{}
	for _, c := range schema {
		nameByID[c.ID] = c.Name
	}

	for _, spec := range entitySpecs {
		for _, f := range spec.Fields {
			if f.Type != FID && f.Type != FIDs {
				if f.Target != "" {
					t.Errorf("%s --%s has a Target but is not a relation field", spec.Name, f.flagName())
				}
				continue
			}
			var want string
			for _, sf := range schema[spec.Collection].Fields {
				if sf.Name == f.Name {
					want = nameByID[sf.CollectionID]
				}
			}
			if want == "" {
				t.Errorf("%s --%s: the schema has no relation target for %q.\n%s", spec.Name, f.flagName(), f.Name, refreshHint)
				continue
			}
			if _, modelled := specByCollection(want); !modelled {
				want = "" // users: no EntitySpec, so the flag stays id-only
			}
			if f.Target != want {
				t.Errorf("%s --%s: Target is %q, but the platform's relation points at %q", spec.Name, f.flagName(), f.Target, want)
			}
		}
	}
}

// neverExposed are fields no entity spec should carry a flag for, whatever the
// collection: PocketBase internals, server-managed timestamps, and the tenancy
// column the CLI injects itself from the active organization.
var neverExposed = map[string]bool{
	"id":              true,
	"created":         true,
	"updated":         true,
	"organization":    true, // injected from the active org, never typed by a user
	"tokenKey":        true, // auth internals
	"emailVisibility": true,
	"verified":        true,
}

// deliberatelyOmitted records, per collection, the fields the CLI can see and
// chooses not to expose -- with the reason, because "why is there no flag for
// this" is the question this list exists to answer. A platform field that is
// neither exposed nor listed here fails the test, which is the point: that is
// what drift looks like on the day it happens.
var deliberatelyOmitted = map[string][]string{
	// The activity feed is read-only, so "exposed" here means a table column
	// rather than a flag -- `get` and `-o json` return the whole record either
	// way. These three are left out of the columns on purpose: two are the
	// machine-readable half of a pair whose label is already shown, and
	// actor_type distinguishes a user from a superuser, which is an operator
	// distinction a tenant reading its own feed has no use for. All three are
	// still the right things to FILTER on -- resource_id in particular is what
	// makes the feed correlatable from the record side:
	//
	//	stone activity ls --filter 'resource_id="<id>"'
	"activity": {"actor", "actor_type", "resource_id"},

	// A file upload. The CLI has no multipart path, so floorplans, photos and
	// logos are console-only; docs say as much.
	//
	// locations.path is the other kind: server-derived (ADR 0004). The
	// platform's hook is its only writer and overwrites whatever a client
	// sends, so a flag would report success and change nothing. It is the
	// right thing to FILTER on -- everything under BD-3 is one substring:
	//
	//	stone location ls --filter 'path~"/BD-3/"'
	"things":        {"photo"},
	"locations":     {"floorplan", "photo", "path"},
	"organizations": {"logo", "is_system_org", "is_operator_org"},

	// Secret material and server-derived state. The credential itself is
	// readable by the identity that owns it, but nothing types it in.
	// public_key is no longer here: a device_key identity takes it typed in
	// (pb-nats v0.5.0), so it is a flag.
	"nats_users": {"private_key", "seed", "jwt", "creds_file"},
	"nebula_hosts": {"certificate", "private_key", "ca_certificate", "config_yaml", "expires_at",
		// pb-nebula (v0.6.0+) moves a certificate here when the host stops
		// holding it, and builds every peer's pki.blocklist from both lists.
		// Server-derived, and a value written back would lift a revocation.
		"revoked_certificates", "retired_certificates"},
	"nebula_ca": {
		"certificate", "private_key",
		// The rotation trigger and its material: see routeOnlyFields.
		"rotate", "next_certificate", "next_private_key", "previous_certificate", "rotated_at",
	},

	// pb-nats writes a cutoff here when a key leaves allowed_importers. It is
	// server-derived, and a stale value written back would lift a revocation.
	"nats_account_exports": {"revocations"},

	// Account keys are operator-level, and the two signing-key triggers are a
	// route (POST /api/org/nats-account/keys), not fields a tenant writes.
	// rotate_keys is listed because pb-nats watches it, not because the CLI
	// should offer it.
	"nats_accounts": {
		// Which account at Synadia Cloud this is. Hidden, written by the platform.
		"synadia_account_id", "synadia_key_group_id",
		"public_key", "private_key", "seed",
		"signing_public_key", "signing_private_key", "signing_seed",
		"signing_keys", "signing_keys_private",
		"add_signing_key", "remove_signing_key", "rotate_keys",
		"jwt", "active", "revocations",
	},
}

// routeOnlyFields are fields that DO exist on a live collection and must never
// become CLI flags, because the collection's updateRule does not let a tenant
// write them -- the operation lives behind a platform route instead.
//
// This is a different failure from the one the two tests above catch, and
// neither of them would see it. A flag here would name a real field, so the
// "collection has no such field" check passes; the write simply 404s at the rule
// layer, on a command that looks exactly like every other update.
//
// It is also the hole that let `nebula-ca --rotate-keys` exist: that flag named
// a field that never existed anywhere, but the same flag naming a field that
// exists-and-is-forbidden would have been just as broken and even quieter.
var routeOnlyFields = map[string]map[string]string{
	"nebula_ca": {
		"rotate": "nebula_ca.updateRule is operator-only; use `stone nebula ca-rotate`",
		// The material a rotation produces. Server-generated, readable via
		// `get`, never typed in.
		"next_certificate":     "server-generated during rotation",
		"next_private_key":     "server-generated during rotation, and hidden from the API",
		"previous_certificate": "server-generated during rotation",
		"rotated_at":           "server-generated during rotation",
	},
	"nats_accounts": {
		"rotate_keys":        "nats_accounts.updateRule is operator-only; use `stone nats account-keys rotate`",
		"add_signing_key":    "operator-only rule; use `stone nats account-keys add-signing`",
		"remove_signing_key": "operator-only rule; use `stone nats account-keys remove-signing`",
	},
}

func TestRouteOnlyFieldsAreNotFlags(t *testing.T) {
	for _, spec := range entitySpecs {
		forbidden, ok := routeOnlyFields[spec.Collection]
		if !ok {
			continue
		}
		t.Run(spec.Name, func(t *testing.T) {
			for _, f := range spec.Fields {
				if why, bad := forbidden[f.Name]; bad {
					t.Errorf("field %q has a --%s flag, but a tenant cannot write it: %s.\n"+
						"The command would look like every other update and 404 at the rule layer.",
						f.Name, f.flagName(), why)
				}
			}
		})
	}
}

func loadVendoredSchema(t *testing.T) map[string]schemaCollection {
	t.Helper()

	raw, err := os.ReadFile(vendoredSchema)
	if err != nil {
		t.Fatalf("reading %s: %v\n%s", vendoredSchema, err, refreshHint)
	}

	var collections []schemaCollection
	if err := json.Unmarshal(raw, &collections); err != nil {
		t.Fatalf("parsing %s: %v", vendoredSchema, err)
	}

	byName := make(map[string]schemaCollection, len(collections))
	for _, c := range collections {
		byName[c.Name] = c
	}
	return byName
}

func TestSpecFieldsExistInThePlatformSchema(t *testing.T) {
	schema := loadVendoredSchema(t)

	for _, spec := range entitySpecs {
		t.Run(spec.Name, func(t *testing.T) {
			collection, ok := schema[spec.Collection]
			if !ok {
				t.Fatalf("collection %q is not in the platform schema: every command for this entity would 404.\n%s",
					spec.Collection, refreshHint)
			}

			known := map[string]bool{}
			for _, f := range collection.Fields {
				known[f.Name] = true
			}

			for _, f := range spec.Fields {
				if !known[f.Name] {
					t.Errorf("field %q has a --%s flag but the collection has no such field: PocketBase discards the write and the command reports success.\n%s",
						f.Name, f.flagName(), refreshHint)
				}
			}

			// A column the collection does not have renders empty in every `ls`
			// forever, with nothing to indicate why.
			for _, col := range spec.KeyColumns {
				if !known[col] {
					t.Errorf("KeyColumns names %q, which the collection does not have: the column would always render empty.\n%s", col, refreshHint)
				}
			}

			// resolveRecordID filters on this; a field that is not there makes
			// every natural-key lookup an opaque 400.
			if spec.LookupKey != "" && !known[spec.LookupKey] {
				t.Errorf("LookupKey %q is not a field on the collection.\n%s", spec.LookupKey, refreshHint)
			}
		})
	}
}

// The other direction, and the one that actually catches the CLI lagging a
// platform release: a field the platform has that the CLI neither exposes nor
// records a reason for.
func TestPlatformFieldsAreEitherExposedOrExplained(t *testing.T) {
	schema := loadVendoredSchema(t)

	for _, spec := range entitySpecs {
		t.Run(spec.Name, func(t *testing.T) {
			collection, ok := schema[spec.Collection]
			if !ok {
				t.Skipf("collection %q missing from the vendored schema; covered by the test above", spec.Collection)
			}

			// A field counts as accounted for if the CLI can write it, shows it
			// as a column (read-only on purpose, e.g. an expiry the server
			// computes), or is listed as omitted.
			accounted := map[string]bool{}
			for _, f := range spec.Fields {
				accounted[f.Name] = true
			}
			for _, c := range spec.KeyColumns {
				accounted[c] = true
			}
			for _, f := range deliberatelyOmitted[spec.Collection] {
				accounted[f] = true
			}

			var unexplained []string
			for _, f := range collection.Fields {
				if neverExposed[f.Name] || accounted[f.Name] {
					continue
				}
				unexplained = append(unexplained, f.Name+" ("+f.Type+")")
			}

			if len(unexplained) > 0 {
				sort.Strings(unexplained)
				t.Errorf("the platform has fields this CLI neither exposes nor explains: %s\n"+
					"Either add them to the %s spec, or add them to deliberatelyOmitted[%q] with the reason.",
					strings.Join(unexplained, ", "), spec.Name, spec.Collection)
			}
		})
	}
}

// Guards the two lists above against rotting in the opposite direction: an
// entry for a field that no longer exists, or one the CLI has since started
// exposing, is stale bookkeeping that hides the next real drift.
func TestOmissionListsHaveNoStaleEntries(t *testing.T) {
	schema := loadVendoredSchema(t)

	specByCollection := map[string]EntitySpec{}
	for _, s := range entitySpecs {
		specByCollection[s.Collection] = s
	}

	for collection, omitted := range deliberatelyOmitted {
		t.Run(collection, func(t *testing.T) {
			c, ok := schema[collection]
			if !ok {
				t.Fatalf("deliberatelyOmitted names collection %q, which is not in the schema", collection)
			}
			known := map[string]bool{}
			for _, f := range c.Fields {
				known[f.Name] = true
			}

			spec := specByCollection[collection]
			for _, f := range omitted {
				if !known[f] {
					t.Errorf("listed as omitted but the platform no longer has it: %q -- drop the entry", f)
				}
				if spec.field(f) != nil {
					t.Errorf("listed as omitted but the spec exposes it: %q -- drop the entry", f)
				}
			}
		})
	}

	// routeOnlyFields says these fields exist and are forbidden. An entry for one
	// the platform has dropped guards nothing.
	for collection, fields := range routeOnlyFields {
		t.Run(collection+"/route-only", func(t *testing.T) {
			c, ok := schema[collection]
			if !ok {
				t.Fatalf("routeOnlyFields names collection %q, which is not in the schema", collection)
			}
			known := map[string]bool{}
			for _, f := range c.Fields {
				known[f.Name] = true
			}
			for f := range fields {
				if !known[f] {
					t.Errorf("routeOnlyFields lists %q, which the platform no longer has -- drop the entry", f)
				}
			}
		})
	}
}

// The vendored file is data the tests above trust completely, so a truncated or
// half-copied schema should fail as itself rather than as twenty confusing
// field errors.
func TestVendoredSchemaLooksComplete(t *testing.T) {
	schema := loadVendoredSchema(t)

	// Collections the CLI drives, plus ones it deliberately does not, as a
	// shape check on the file rather than a check on the CLI.
	for _, want := range []string{"things", "locations", "organizations", "memberships", "nats_users", "nebula_hosts", "audit_logs"} {
		if _, ok := schema[want]; !ok {
			t.Errorf("collection %q missing: the vendored schema looks partial.\n%s", want, refreshHint)
		}
	}

	for name, c := range schema {
		if len(c.Fields) == 0 {
			t.Errorf("collection %q has no fields, which no real collection does", name)
		}
	}

	if _, err := os.Stat("testdata/schema-source.txt"); err != nil {
		t.Errorf("testdata/schema-source.txt is missing: nothing records which platform version the vendored schema came from")
	}
}

// notAnEntity records, per collection, why the CLI models no entity for it.
//
// The three tests above all start from entitySpecs and ask whether each spec
// still matches the platform. None of them can see the drift that runs the other
// way: a collection the platform added that the CLI models NOTHING for. Every
// per-spec check simply does not run, the suite stays green, and the feature is
// missing rather than broken -- which is how `activity` shipped in platform
// v0.8.0 and went unnoticed here through a schema refresh.
//
// So this list is the other half of the vendored schema's job. A new collection
// fails until someone either writes a spec for it or says here why not.
var notAnEntity = map[string]string{
	// Operator-only, by API rule. A tenant command for these would 404, and an
	// operator has the console and the PocketBase admin UI.
	"audit_logs":           "operator-only forensic trail with full record snapshots; no organization column, so it cannot be tenant-scoped",
	"email_templates":      "superuser-only; edited in the operator console",
	"nats_system_operator": "the NATS operator singleton, superuser-only; its public half reaches an edge box through GET /api/me/leaf-config",
	"nats_publish_queue":   "pb-nats's internal outbox for account claims; server-owned plumbing, not a tenant resource",
	"org_stats":            "operator-only view of per-organization counts; its rule replaces the rules of the tables it reads",

	// Users are managed through the collections the CLI does expose.
	"users": "a user is reached through memberships and invites here; self-service account editing belongs to the console",
}

func TestEveryPlatformCollectionIsAccountedFor(t *testing.T) {
	schema := loadVendoredSchema(t)

	modelled := map[string]bool{}
	for _, s := range entitySpecs {
		modelled[s.Collection] = true
	}

	for name := range schema {
		if modelled[name] || notAnEntity[name] != "" {
			continue
		}
		t.Errorf("the platform has a %q collection that this CLI does not model: no command reaches it.\n"+
			"Either add an EntitySpec, or add notAnEntity[%q] with the reason it has none.\n%s",
			name, name, refreshHint)
	}

	// The reverse, so the list does not outlive the collections it excuses.
	for name := range notAnEntity {
		if _, ok := schema[name]; !ok {
			t.Errorf("notAnEntity excuses %q, which the platform no longer has -- drop the entry", name)
		}
		if modelled[name] {
			t.Errorf("notAnEntity excuses %q, but entitySpecs now models it -- drop the entry", name)
		}
	}
}
