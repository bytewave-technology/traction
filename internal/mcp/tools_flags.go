package mcp

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/traction-analytics/traction/internal/store"
)

func bps(percent float64) int { return int(math.Round(percent * 100)) }

func flagConditions(desc string) object {
	return arr(desc, obj(
		opt("source", object{"type": "string", "pattern": "^(user|person|group:.+)$", "description": `Where the property lives: "user" (default), or "group:" and a group type from list_group_types, like "group:company".`}),
		opt("property", str("Property key, like email, plan or $browser. Not used by in_segment and in_cohort.")),
		req("operator", enum("in_segment takes a segment key as value, in_cohort a cohort id.",
			"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "regex", "in", "not_in", "gt", "gte", "lt", "lte",
			"semver_eq", "semver_gt", "semver_gte", "semver_lt", "semver_lte", "exists", "not_exists", "is_true", "is_false",
			"in_segment", "not_in_segment", "in_cohort", "not_in_cohort", "in_group")),
		opt("value", anything("Value to compare with.")),
	))
}

func flagVariants() object {
	return arr("Values the flag can have. The first is what people get while it is off, the last what they get when it is on. A boolean flag does not need them.", obj(
		req("key", str("Key, like control.")), opt("name", str("Name.")), req("value", anything("What the code receives.")),
		opt("payload", anything("Extra data for the code.")), opt("description", str("Description."))))
}

func weights(desc string) object {
	return object{"type": "object", "description": desc + ` Percent by variant key, adding up to 100: {"control": 50, "test": 50}.`}
}

// flagRef finds a flag by id or key. envID "" gives it with no configuration.
func (c *Call) flagRef(ref, envID string) (*store.FeatureFlag, error) {
	f, err := c.srv.Flags.GetFlag(c.ctx, c.project.ID, ref, envID)
	if errors.Is(err, store.ErrNotFound) {
		f, err = c.srv.Flags.GetFlagByKey(c.ctx, c.project.ID, ref, envID)
	}
	if errors.Is(err, store.ErrNotFound) {
		return nil, fail("not_found", "there is no flag "+ref+" in "+c.project.Name, "Take the key from list_flags.")
	}
	return f, err
}

// liveTargeting asks for the permission to change production when a flag that
// there targets something that match recognizes. A change to a cohort, a
// segment or a group would otherwise be a way around flags:release.
func (c *Call) liveTargeting(envs []store.Environment, match func(source, cohortOrSegment string) bool) error {
	if c.need("flags:release") == nil {
		return nil
	}
	segments, err := c.srv.Flags.ListSegments(c.ctx, c.project.ID)
	if err != nil {
		return err
	}
	bySegment := map[string]store.FlagSegment{}
	for _, s := range segments {
		bySegment[s.Key] = s
	}
	var hit func(conds []store.FlagCondition, groups [][]store.FlagCondition, depth int) bool
	hit = func(conds []store.FlagCondition, groups [][]store.FlagCondition, depth int) bool {
		for _, set := range append([][]store.FlagCondition{conds}, groups...) {
			for _, cond := range set {
				ref := ""
				switch cond.Operator {
				case "in_cohort", "not_in_cohort", "in_segment", "not_in_segment":
					ref = fmt.Sprint(cond.Value)
				}
				source := cond.Source
				if cond.Operator == "in_group" {
					source = "group:" + fmt.Sprint(cond.Value)
				}
				if match(source, ref) {
					return true
				}
				if s, ok := bySegment[ref]; ok && depth < 5 && hit(s.Conditions, s.OrGroups, depth+1) {
					return true
				}
			}
		}
		return false
	}
	for _, e := range envs {
		if !production(e) {
			continue
		}
		flags, err := c.srv.Flags.ListFlags(c.ctx, c.project.ID, e.ID, false)
		if err != nil {
			return err
		}
		for _, f := range flags {
			if f.Config == nil {
				continue
			}
			for _, r := range f.Config.Rules {
				if hit(r.Conditions, r.OrGroups, 0) {
					return c.need("flags:release")
				}
			}
		}
	}
	return nil
}

// everywhere is a flag with its state in each environment.
func (c *Call) everywhere(f *store.FeatureFlag) (object, error) {
	envs, err := c.environments()
	if err != nil {
		return nil, err
	}
	states := []object{}
	for _, e := range envs {
		full, err := c.srv.Flags.GetFlag(c.ctx, c.project.ID, f.ID, e.ID)
		if err != nil {
			return nil, err
		}
		states = append(states, object{"environment": e.Key, "production": production(e), "config": full.Config, "evaluations_7d": full.EvalCount7d, "last_evaluated_at": full.LastEvalAt})
	}
	plain := *f
	plain.Config = nil
	return object{"flag": generic(plain), "environments": generic(states), "url": c.link("/flags/" + seg(f.Key))}, nil
}

// generic turns a Go value into plain JSON, the form tidy works on.
func generic(v any) any {
	var out any
	_ = decodeArg(v, &out)
	return out
}

func flagArg() field { return req("flag", str("Flag key or id.")) }
func reasonArg() field {
	return opt("reason", str("Why, in a few words. It stays in the history people read."))
}

func flagTools() []*Tool {
	changed := func(c *Call, res map[string]any, err error) (any, error) {
		if err != nil {
			return nil, err
		}
		return object{"config": res["config"]}, nil
	}
	return []*Tool{
		{
			Name: "list_flags", Title: "List feature flags", Scope: "flags:read", Access: accessRead,
			Description: "Feature flags with their state in one environment, how often they are read and which look forgotten (is_stale).",
			Input:       obj(opt("environment", str("Environment key. Default: production.")), opt("archived", boo("Include archived flags."))),
			Run: func(c *Call) (any, error) {
				e, err := c.environment(c.str("environment"), false)
				if err != nil {
					return nil, err
				}
				q := c.query("archived")
				q.Set("env_id", e.ID)
				res, err := c.api("GET", "/flags", q, nil)
				if err != nil {
					return nil, err
				}
				res["environment"] = e.Key
				return res, nil
			},
		},
		{
			Name: "get_flag", Title: "Open a feature flag", Scope: "flags:read", Access: accessRead,
			Description: "One flag: variants, and rules, rollout and schedule in every environment.",
			Input:       obj(flagArg()),
			Run: func(c *Call) (any, error) {
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return nil, err
				}
				return c.everywhere(f)
			},
		},
		{
			Name: "create_flag", Title: "Create a feature flag", Scope: "flags:write", Access: accessWrite,
			Description: "Create a flag, switched off in every environment. Then turn it on where you want with set_flag_rollout.",
			Input: obj(req("key", str("Key the code uses: letters, digits, dots, dashes, underscores. It cannot change later.")), opt("name", str("Name.")), opt("description", str("What it controls.")),
				opt("type", enum(`Default "boolean".`, "boolean", "string", "number", "json")), opt("variants", flagVariants()), opt("tags", strs("Tags.")), opt("owner", str("Who looks after it.")),
				opt("temporary", boo("It should be removed after the release.")), opt("expires_at", str("When it should be gone, as 2026-12-31T00:00:00Z.")),
				opt("is_kill_switch", boo("It turns something off in an emergency.")), opt("hash_attribute", str(`What a rollout is split by. Default "distinct_id". "group:company" gives everyone in a company the same value.`)), reasonArg()),
			Run: func(c *Call) (any, error) {
				if err := checkDate(c, "expires_at"); err != nil {
					return nil, err
				}
				body := c.pick("key", "name", "description", "type", "variants", "tags", "owner", "temporary", "expires_at", "is_kill_switch", "hash_attribute")
				body["reason"] = c.reason()
				res, err := c.api("POST", "/flags", nil, body)
				if err != nil {
					return nil, err
				}
				return object{"flag": res["flag"], "url": c.link("/flags/" + seg(c.str("key"))), "next": "It is off everywhere. Turn it on with set_flag_rollout."}, nil
			},
		},
		{
			Name: "update_flag", Title: "Change what a flag is", Scope: "flags:write", Access: accessWrite, Idempotent: true,
			Description: "Change a flag's name, description, tags, owner or expiry. Changing variants, salt or hash_attribute changes what people get in every environment, and needs flags:release. For who gets it, use set_flag_rollout.",
			Input: obj(flagArg(), opt("name", str("Name.")), opt("description", str("Description.")), opt("tags", strs("Tags. Replaced whole.")), opt("owner", str("Who looks after it.")),
				opt("temporary", boo("It should be removed after the release.")), opt("expires_at", str("When it should be gone, as 2026-12-31T00:00:00Z.")), opt("is_kill_switch", boo("It turns something off in an emergency.")),
				opt("variants", flagVariants()), opt("hash_attribute", str("What a rollout is split by. A change moves people between variants.")), opt("salt", str("A new one deals people into variants again."))),
			Run: func(c *Call) (any, error) {
				if c.has("variants") || c.has("hash_attribute") || c.has("salt") {
					if err := c.need("flags:release"); err != nil {
						return nil, err
					}
				}
				if err := checkDate(c, "expires_at"); err != nil {
					return nil, err
				}
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return nil, err
				}
				body := c.pick("name", "description", "tags", "owner", "temporary", "expires_at", "is_kill_switch", "variants", "hash_attribute", "salt")
				return reply(c.api("PATCH", "/flags/"+seg(f.ID), nil, body))
			},
		},
		{
			Name: "set_flag_rollout", Title: "Set who gets a flag", Scope: "flags:write", Access: accessWrite, Idempotent: true,
			Description: "Turn a flag on or off in one environment, and set who gets what: percentage, variants, rules, overrides, prerequisites and schedule. Only what you give changes; lists are replaced whole. " +
				"Each change is a version you can go back to with rollback_flag. Production needs flags:release. Order: off, prerequisites, overrides, first rule that matches, then the default rollout.",
			Input: obj(flagArg(), req("environment", str("Environment key.")), opt("enabled", boo("Turn it on or off.")),
				opt("rollout_percent", percent("Share of people who get default_variant. The rest get off_variant. It clears variant_weights.")),
				opt("variant_weights", weights("Split everyone between variants.")),
				opt("default_variant", str("Variant for people in the rollout.")), opt("off_variant", str("Variant while it is off, and for people out of the rollout.")),
				opt("rules", arr("Rules, the first that matches wins. Give all of them.", obj(
					opt("description", str("What the rule is for.")), opt("conditions", flagConditions("All of these must match. Empty matches everyone.")),
					opt("or_groups", arr("Alternatives: any of these lists of conditions. Used instead of conditions.", flagConditions("All of these must match."))),
					opt("variant", str("Variant for people who match. Default: the default variant.")), opt("variant_weights", weights("Split the people who match.")),
					opt("rollout_percent", percent("Share of the people who match. Default 100.")),
				))),
				opt("overrides", arr("One value for one person or group, before any rule. Give all of them.", obj(
					req("attribute", str("distinct_id, email or another property.")), req("value", str("Its value.")), req("variant", str("Variant they get."))))),
				opt("prerequisites", arr("Other flags that must be on first. Give all of them.", obj(
					req("flag", str("Flag key.")), opt("variant", str("Variant it must have. Default: on."))))),
				opt("schedule", arr("Changes that happen by themselves. Give all of them.", obj(
					req("at", str("When, as 2026-12-31T12:00:00Z.")), opt("enabled", boo("Turn it on or off.")), opt("rollout_percent", percent("New share.")),
					opt("variant", str("New default variant.")), opt("variant_weights", weights("New split."))))),
				reasonArg()),
			Run: setRollout,
		},
		{
			Name: "copy_flag_config", Title: "Copy a flag to another environment", Scope: "flags:write", Access: accessWrite, Idempotent: true,
			Description: "Copy a flag's state, rules and rollout from one environment to another, like staging to production.",
			Input:       obj(flagArg(), req("from", str("Environment key to copy from.")), req("to", str("Environment key to change.")), reasonArg()),
			Run: func(c *Call) (any, error) {
				from, err := c.environment(c.str("from"), true)
				if err != nil {
					return nil, err
				}
				to, err := c.environment(c.str("to"), true)
				if err != nil {
					return nil, err
				}
				if err := c.release(to); err != nil {
					return nil, err
				}
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return nil, err
				}
				res, err := c.api("POST", "/flags/"+seg(f.ID)+"/copy-config", nil, object{"from_env_id": from.ID, "to_env_id": to.ID, "reason": c.reason()})
				return changed(c, res, err)
			},
		},
		{
			Name: "list_flag_history", Title: "Read a flag's history", Scope: "flags:read", Access: accessRead,
			Description: "Every version of a flag in an environment: who changed it, when, why and what it was.",
			Input:       obj(flagArg(), opt("environment", str("Environment key. Default: production.")), opt("limit", whole("Default 20.", 1, 100))),
			Run: func(c *Call) (any, error) {
				e, err := c.environment(c.str("environment"), false)
				if err != nil {
					return nil, err
				}
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return nil, err
				}
				q := c.query("limit")
				if !c.has("limit") {
					q.Set("limit", "20")
				}
				res, err := c.api("GET", "/flags/"+seg(f.ID)+"/environments/"+seg(e.ID)+"/revisions", q, nil)
				if err != nil {
					return nil, err
				}
				res["environment"] = e.Key
				return res, nil
			},
		},
		{
			Name: "rollback_flag", Title: "Go back to an earlier version of a flag", Scope: "flags:write", Access: accessWrite, Idempotent: true,
			Description: "Put a flag back as it was in an earlier version, in one environment. It becomes a new version, so nothing is lost.",
			Input:       obj(flagArg(), req("environment", str("Environment key.")), req("version", whole("Version, from list_flag_history.", 1, 1_000_000)), reasonArg()),
			Run: func(c *Call) (any, error) {
				e, err := c.environment(c.str("environment"), true)
				if err != nil {
					return nil, err
				}
				if err := c.release(e); err != nil {
					return nil, err
				}
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return nil, err
				}
				res, err := c.api("POST", "/flags/"+seg(f.ID)+"/environments/"+seg(e.ID)+"/rollback", nil, object{"version": c.args["version"], "reason": c.reason()})
				return changed(c, res, err)
			},
		},
		{
			Name: "archive_flag", Title: "Archive or restore a flag", Scope: "flags:release", Access: accessWrite, Idempotent: true,
			Description: "Archive a flag that the code no longer reads, or bring it back. Code that still reads an archived flag gets its own default, in every environment.",
			Input:       obj(flagArg(), opt("archived", boo("Default true. false brings it back."))),
			Run: func(c *Call) (any, error) {
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return nil, err
				}
				archived := !c.has("archived") || c.flag("archived")
				if _, err := c.api("POST", "/flags/"+seg(f.ID)+"/archive", nil, object{"archived": archived}); err != nil {
					return nil, err
				}
				return object{"flag": f.Key, "archived": archived}, nil
			},
		},
		{
			Name: "delete_flag", Title: "Delete a flag", Scope: "flags:release", Access: accessDestructive, Idempotent: true,
			Description: "Delete a flag with its history, in every environment. It cannot be undone; archive_flag can.",
			Input:       obj(flagArg()),
			Confirm: func(c *Call) (string, error) {
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("Delete the flag %q from %s, in every environment, with its history? It was read %d times in the last 7 days. Code that still reads it gets its own default. It cannot be undone; archiving can.",
					f.Key, c.project.Name, f.EvalCount7d), nil
			},
			Run: func(c *Call) (any, error) {
				f, err := c.flagRef(c.str("flag"), "")
				if err != nil {
					return nil, err
				}
				if _, err := c.api("DELETE", "/flags/"+seg(f.ID), nil, nil); err != nil {
					return nil, err
				}
				return object{"deleted": f.Key}, nil
			},
		},
		{
			Name: "test_flag", Title: "Test flags for a person", Scope: "flags:read", Access: accessRead,
			Description: "What a person gets from one flag, or from all, and why, step by step. Nothing is recorded.",
			Input: obj(opt("flag", str("Flag key or id. Leave it out for every flag.")), opt("environment", str("Environment key. Default: production.")), req("distinct_id", str("The person. Their stored properties are used.")),
				opt("properties", dict("Properties to test with, over the stored ones.")), opt("groups", dict(`Properties of their groups by type: {"company": {"plan": "pro"}}.`))),
			Run: func(c *Call) (any, error) {
				e, err := c.environment(c.str("environment"), false)
				if err != nil {
					return nil, err
				}
				body := c.pick("distinct_id", "properties", "groups")
				body["environment_id"] = e.ID
				if c.str("flag") != "" {
					f, err := c.flagRef(c.str("flag"), "")
					if err != nil {
						return nil, err
					}
					body["flag_key"] = f.Key
				}
				res, err := c.api("POST", "/flags/playground", nil, body)
				if err != nil {
					return nil, err
				}
				res["environment"] = e.Key
				return res, nil
			},
		},

		{
			Name: "list_segments", Title: "List segments", Scope: "flags:read", Access: accessRead,
			Description: "Segments: named sets of conditions that flag rules share.", Run: get("/segments"),
		},
		{
			Name: "create_segment", Title: "Create a segment", Scope: "flags:write", Access: accessWrite,
			Description: "Create a named set of conditions for flag rules, used with the in_segment operator.",
			Input:       obj(append([]field{req("key", str("Key, used in rules.")), opt("name", str("Name."))}, segmentFields()...)...),
			Run:         func(c *Call) (any, error) { return reply(c.api("POST", "/segments", nil, c.args)) },
		},
		{
			Name: "update_segment", Title: "Change a segment", Scope: "flags:write", Access: accessWrite, Idempotent: true,
			Description: "Change a segment. Every flag that uses it changes with it, so flags:release is needed when one of them is in production. Only what you give changes; lists are replaced whole.",
			Input:       obj(append([]field{req("id", str("Segment id.")), opt("name", str("Name."))}, segmentFields()...)...),
			Run: func(c *Call) (any, error) {
				seg0, err := c.find("/segments", "segments", c.str("id"), "segment", "list_segments")
				if err != nil {
					return nil, err
				}
				if err := segmentGuard(c, seg0); err != nil {
					return nil, err
				}
				body := c.pick("name", "description", "conditions", "or_groups", "included_ids", "excluded_ids")
				if !c.has("description") {
					body["description"] = seg0["description"]
				}
				return reply(c.api("PATCH", "/segments/"+seg(c.str("id")), nil, body))
			},
		},
		removal{tool: "delete_segment", title: "Delete a segment", kind: "segment", scope: "flags:write", path: "/segments", key: "segments", listTool: "list_segments",
			lost: "Flag rules that use it stop matching anyone.", guard: segmentGuard}.Tool(),
	}
}

func segmentFields() []field {
	return []field{
		opt("description", str("Who is in it.")), opt("conditions", flagConditions("All of these must match.")),
		opt("or_groups", arr("Alternatives: any of these lists of conditions.", flagConditions("All of these must match."))),
		opt("included_ids", strs("Distinct ids that are always in.")), opt("excluded_ids", strs("Distinct ids that are always out.")),
	}
}

func segmentGuard(c *Call, item map[string]any) error {
	envs, err := c.environments()
	if err != nil {
		return err
	}
	return c.liveTargeting(envs, func(_, segment string) bool { return segment != "" && segment == item["key"] })
}

func checkDate(c *Call, name string) error {
	if s := c.str(name); s != "" {
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			return fail("invalid_arguments", name+" must be a date like 2026-12-31T00:00:00Z", "")
		}
	}
	return nil
}

type rolloutArgs struct {
	Rules []struct {
		Description string                  `json:"description"`
		Conditions  []store.FlagCondition   `json:"conditions"`
		OrGroups    [][]store.FlagCondition `json:"or_groups"`
		Variant     string                  `json:"variant"`
		Weights     map[string]float64      `json:"variant_weights"`
		Rollout     *float64                `json:"rollout_percent"`
	} `json:"rules"`
	Overrides []struct {
		Attribute, Value, Variant string
	} `json:"overrides"`
	Prerequisites []struct {
		Flag, Variant string
	} `json:"prerequisites"`
	Schedule []struct {
		At      time.Time          `json:"at"`
		Enabled *bool              `json:"enabled"`
		Rollout *float64           `json:"rollout_percent"`
		Variant string             `json:"variant"`
		Weights map[string]float64 `json:"variant_weights"`
	} `json:"schedule"`
	Weights map[string]float64 `json:"variant_weights"`
}

func setRollout(c *Call) (any, error) {
	e, err := c.environment(c.str("environment"), true)
	if err != nil {
		return nil, err
	}
	if err := c.release(e); err != nil {
		return nil, err
	}
	f, err := c.flagRef(c.str("flag"), "")
	if err != nil {
		return nil, err
	}
	if f, err = c.srv.Flags.GetFlag(c.ctx, c.project.ID, f.ID, e.ID); err != nil {
		return nil, err
	}
	if f.ArchivedAt != nil {
		return nil, fail("archived", f.Key+" is archived", "Bring it back with archive_flag, archived false.")
	}
	if f.Config == nil {
		return nil, fail("not_found", f.Key+" has no configuration in "+e.Key, "")
	}
	if c.has("rollout_percent") && c.has("variant_weights") {
		return nil, fail("invalid_arguments", "rollout_percent and variant_weights exclude each other", "Use variant_weights to split between variants, rollout_percent for one variant.")
	}
	var a rolloutArgs
	if err := decodeArg(c.args, &a); err != nil {
		return nil, err
	}

	// A wrong variant key would leave people with nothing, silently.
	known, keys := map[string]bool{}, ""
	for _, vr := range f.Variants {
		known[vr.Key] = true
		keys += " " + vr.Key
	}
	variant := func(key string) error {
		if key != "" && !known[key] {
			return fail("invalid_arguments", f.Key+" has no variant "+key, "It has:"+keys+".")
		}
		return nil
	}
	split := func(w map[string]float64) (map[string]int, error) {
		if len(w) == 0 {
			return nil, nil
		}
		out, sum := map[string]int{}, 0
		for k, p := range w {
			if err := variant(k); err != nil {
				return nil, err
			}
			if p < 0 {
				return nil, fail("invalid_arguments", "a weight cannot be negative", "")
			}
			out[k] = bps(p)
			sum += out[k]
		}
		if sum != 10000 {
			return nil, fail("invalid_arguments", fmt.Sprintf("the weights add up to %g, not 100", float64(sum)/100), "")
		}
		return out, nil
	}

	cfg := *f.Config
	before := generic(cfg)
	if c.has("enabled") {
		cfg.Enabled = c.flag("enabled")
	}
	if c.has("default_variant") {
		cfg.DefaultVariantKey = c.str("default_variant")
	}
	if c.has("off_variant") {
		cfg.OffVariantKey = c.str("off_variant")
	}
	for _, k := range []string{cfg.DefaultVariantKey, cfg.OffVariantKey} {
		if err := variant(k); err != nil {
			return nil, err
		}
	}
	if c.has("rollout_percent") {
		cfg.RolloutBps, cfg.DefaultWeights = bps(c.float("rollout_percent")), map[string]int{}
	}
	if c.has("variant_weights") {
		if cfg.DefaultWeights, err = split(a.Weights); err != nil {
			return nil, err
		}
	}
	if c.has("rules") {
		cfg.Rules = []store.FlagRuleGroup{}
		for i, r := range a.Rules {
			if err := variant(r.Variant); err != nil {
				return nil, err
			}
			w, err := split(r.Weights)
			if err != nil {
				return nil, err
			}
			rule := store.FlagRuleGroup{ID: fmt.Sprintf("rule_%d", i+1), Description: r.Description, Conditions: r.Conditions, OrGroups: r.OrGroups, VariantKey: r.Variant, Weights: w, RolloutBps: 10000}
			if rule.Conditions == nil {
				rule.Conditions = []store.FlagCondition{}
			}
			if r.Rollout != nil {
				if rule.RolloutBps = bps(*r.Rollout); rule.RolloutBps == 0 {
					return nil, fail("invalid_arguments", "a rule with a rollout of 0 does nothing", "Leave the rule out, or give the people who match another variant.")
				}
			}
			cfg.Rules = append(cfg.Rules, rule)
		}
	}
	if c.has("overrides") {
		cfg.Overrides = []store.FlagOverride{}
		for _, o := range a.Overrides {
			if err := variant(o.Variant); err != nil {
				return nil, err
			}
			cfg.Overrides = append(cfg.Overrides, store.FlagOverride{Attribute: o.Attribute, Value: o.Value, VariantKey: o.Variant})
		}
	}
	if c.has("prerequisites") {
		cfg.Prerequisites = []store.FlagPrerequisite{}
		for _, p := range a.Prerequisites {
			pf, err := c.flagRef(p.Flag, "")
			if err != nil {
				return nil, err
			}
			if pf.ID == f.ID {
				return nil, fail("invalid_arguments", "a flag cannot depend on itself", "")
			}
			cfg.Prerequisites = append(cfg.Prerequisites, store.FlagPrerequisite{FlagKey: pf.Key, VariantKey: p.Variant})
		}
	}
	if c.has("schedule") {
		cfg.Schedule = []store.FlagScheduleStep{}
		for _, st := range a.Schedule {
			if err := variant(st.Variant); err != nil {
				return nil, err
			}
			w, err := split(st.Weights)
			if err != nil {
				return nil, err
			}
			step := store.FlagScheduleStep{At: st.At, Enabled: st.Enabled, VariantKey: st.Variant, Weights: w}
			if st.Rollout != nil {
				b := bps(*st.Rollout)
				step.RolloutBps = &b
			}
			cfg.Schedule = append(cfg.Schedule, step)
		}
	}
	res, err := c.api("PUT", "/flags/"+seg(f.ID)+"/environments/"+seg(e.ID), nil, object{"config": cfg, "reason": c.reason()})
	if err != nil {
		return nil, err
	}
	return object{"flag": f.Key, "environment": e.Key, "before": before, "after": res["config"], "undo": fmt.Sprintf("rollback_flag with version %d", f.Config.Version)}, nil
}
