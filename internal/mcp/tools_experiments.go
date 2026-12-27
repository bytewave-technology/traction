package mcp

import (
	"fmt"
	"strings"

	"github.com/traction-analytics/traction/internal/store"
)

func metricFields() []field {
	return []field{
		opt("description", str("What it measures.")),
		opt("type", enum(`"binomial": did it at least once (default). "count": how many times. "revenue" and "continuous": sum or value of property_name. "funnel": finished funnel_steps. "retention": came back. "ratio": event_name over denominator_event.`,
			"binomial", "count", "revenue", "continuous", "funnel", "retention", "ratio")),
		opt("event_name", str("Event name.")), opt("denominator_event", str("Event below the line, for ratio.")), opt("property_name", str("Numeric property, for revenue and continuous.")),
		opt("funnel_steps", strs("Event names in order, for funnel.")), opt("window_hours", whole("Only events this many hours after the exposure. 0 is no limit.", 0, 8760)),
		opt("direction", enum("Which way is good.", "increase_is_good", "decrease_is_good")), opt("is_guardrail", boo("It must not get worse.")),
	}
}

func fieldNames(fields []field) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = f.name
	}
	return out
}

func (c *Call) experiment(id string) (map[string]any, *store.Environment, error) {
	e, err := c.find("/experiments", "experiments", id, "experiment", "list_experiments")
	if err != nil {
		return nil, nil, err
	}
	envID, _ := e["environment_id"].(string)
	env, err := c.environment(envID, true)
	return e, env, err
}

func experimentTools() []*Tool {
	runningGuard := func(c *Call, item map[string]any) error {
		if item["status"] != "running" {
			return nil
		}
		envID, _ := item["environment_id"].(string)
		env, err := c.environment(envID, true)
		if err != nil {
			return err
		}
		return c.release(env)
	}
	return []*Tool{
		{
			Name: "list_experiments", Title: "List experiments", Scope: "experiments:read", Access: accessRead,
			Description: "Experiments with their flag, variants, metrics and status.", Run: get("/experiments"),
		},
		{
			Name: "get_experiment_results", Title: "Read an experiment's results", Scope: "experiments:read", Access: accessRead,
			Description: "Results of an experiment: change against control with confidence intervals and p-values, people per variant, and the checks that say if you can trust them. Read the experiments guide before you call a winner.",
			Input:       obj(req("id", str("Experiment id.")), opt("breakdown", str("Split by a property, like device_type or country."))),
			Run: func(c *Call) (any, error) {
				res, err := c.api("GET", "/experiments/"+seg(c.str("id"))+"/results", c.query("breakdown"), nil)
				if err != nil {
					return nil, err
				}
				res["url"] = c.link("/experiments/" + c.str("id"))
				return res, nil
			},
		},
		{
			Name: "calculate_sample_size", Title: "Calculate a sample size", Scope: "experiments:read", Access: accessRead,
			Description: "How many people an experiment needs to notice a change, and about how many days that takes with the traffic of the metric.",
			Input: obj(opt("metric_id", str("Take the baseline and traffic from this metric.")), opt("minimum_change_percent", object{"type": "number", "description": "Smallest relative change worth noticing. Default 15."}),
				opt("baseline_percent", percent("Current conversion rate, when there is no metric.")), opt("variants", whole("Variants, control included. Default 2.", 2, 20)),
				opt("significance_level", num("Default 0.05.")), opt("power", num("Default 0.8."))),
			Run: func(c *Call) (any, error) {
				q := c.query("metric_id", "variants", "power")
				if c.has("minimum_change_percent") {
					q.Set("mde_pct", fmt.Sprint(c.args["minimum_change_percent"]))
				}
				if c.has("baseline_percent") {
					q.Set("baseline_rate", fmt.Sprint(c.float("baseline_percent")/100))
				}
				if c.has("significance_level") {
					q.Set("alpha", fmt.Sprint(c.args["significance_level"]))
				}
				if c.has("metric_id") {
					if _, err := c.find("/metrics", "metrics", c.str("metric_id"), "metric", "list_metrics"); err != nil {
						return nil, err
					}
				}
				return reply(c.api("GET", "/experiments/power", q, nil))
			},
		},
		{
			Name: "create_experiment", Title: "Create an experiment", Scope: "experiments:write", Access: accessWrite,
			Description: "Create an experiment on a flag, as a draft: nobody is in it until set_experiment_status starts it. Create the flag and the metrics first.",
			Input: obj(req("name", str("Name.")), opt("hypothesis", str("What you expect, and why.")), flagArg(), opt("environment", str("Environment key. Default: production.")),
				req("metrics", arr("What decides it. One primary, and guardrails that must not get worse.", obj(
					req("metric_id", str("Metric id, from list_metrics.")), req("role", enum("Role.", "primary", "secondary", "guardrail"))))),
				opt("variants", arr("Variants of the flag and their share. Default: false (control) and true, half each.", obj(
					req("key", str("Variant key of the flag.")), opt("name", str("Name.")), req("percent", percent("Share. They add up to 100.")), opt("control", boo("Compare the others with this one."))))),
				opt("traffic_percent", percent("Share of people in the experiment. Default 100.")), opt("min_sample_size", whole("People per variant before the results count.", 0, 100_000_000)),
				opt("min_days", whole("Days before the results count.", 0, 365)), opt("significance_level", num("Default 0.05.")), opt("auto_stop_on_guardrail", boo("Pause it when a guardrail gets worse.")),
				opt("hash_attribute", str("What people are split by. Default distinct_id.")), opt("namespace_id", str("Namespace, so that people are in only one of its experiments.")),
				opt("namespace_from_percent", percent("Start of its slice of the namespace.")), opt("namespace_to_percent", percent("End of its slice."))),
			Run: createExperiment,
		},
		{
			Name: "set_experiment_status", Title: "Start, pause or conclude an experiment", Scope: "experiments:write", Access: accessWrite, Idempotent: true,
			Description: "Start an experiment, which turns its flag on and splits people; pause it; or conclude it without a winner. In production this needs flags:release. To roll out a winner, use ship_experiment.",
			Input:       obj(req("id", str("Experiment id.")), req("action", enum("What to do.", "start", "pause", "conclude"))),
			Run: func(c *Call) (any, error) {
				_, env, err := c.experiment(c.str("id"))
				if err != nil {
					return nil, err
				}
				if err := c.release(env); err != nil {
					return nil, err
				}
				return reply(c.api("POST", "/experiments/"+seg(c.str("id"))+"/"+c.str("action"), nil, object{}))
			},
		},
		{
			Name: "ship_experiment", Title: "Ship an experiment's winner", Scope: "flags:release", Access: accessDestructive,
			Description: "End an experiment and give one variant to everyone, in the experiment's environment. The flag can be rolled back later, but the experiment stays ended.",
			Input:       obj(req("id", str("Experiment id.")), req("variant", str("Key of the variant everyone gets."))),
			Confirm: func(c *Call) (string, error) {
				e, env, err := c.experiment(c.str("id"))
				if err != nil {
					return "", err
				}
				if err := experimentHas(e, c.str("variant")); err != nil {
					return "", err
				}
				return fmt.Sprintf("End the experiment %q and give the variant %q to 100%% of people in %s, on the flag %v of %s?", nameOf(e), c.str("variant"), env.Key, e["flag_key"], c.project.Name), nil
			},
			Run: func(c *Call) (any, error) {
				e, _, err := c.experiment(c.str("id"))
				if err != nil {
					return nil, err
				}
				if err := experimentHas(e, c.str("variant")); err != nil {
					return nil, err
				}
				return reply(c.api("POST", "/experiments/"+seg(c.str("id"))+"/ship", nil, object{"variant_key": c.str("variant")}))
			},
		},
		removal{tool: "delete_experiment", title: "Delete an experiment", kind: "experiment", scope: "experiments:write", path: "/experiments", key: "experiments", listTool: "list_experiments",
			lost: "Its setup and results go; its flag stays as it is now.", guard: runningGuard}.Tool(),

		{
			Name: "list_metrics", Title: "List metrics", Scope: "experiments:read", Access: accessRead,
			Description: "Metrics that experiments use.", Run: get("/metrics"),
		},
		{
			Name: "create_metric", Title: "Create a metric", Scope: "experiments:write", Access: accessWrite,
			Description: "Create a metric for experiments. Check the event name with list_event_names first.",
			Input:       obj(append([]field{req("name", str("Name."))}, metricFields()...)...),
			Run: func(c *Call) (any, error) {
				if err := checkMetric(c.args); err != nil {
					return nil, err
				}
				return reply(c.api("POST", "/metrics", nil, c.args))
			},
		},
		{
			Name: "update_metric", Title: "Change a metric", Scope: "experiments:write", Access: accessWrite, Idempotent: true,
			Description: "Change a metric. Results of every experiment that uses it change too, the past ones included. Only what you give changes.",
			Input:       obj(append([]field{req("id", str("Metric id.")), opt("name", str("Name."))}, metricFields()...)...),
			Run: func(c *Call) (any, error) {
				cur, err := c.find("/metrics", "metrics", c.str("id"), "metric", "list_metrics")
				if err != nil {
					return nil, err
				}
				for k, v := range c.args {
					cur[k] = v
				}
				if err := checkMetric(cur); err != nil {
					return nil, err
				}
				return reply(c.api("PATCH", "/metrics/"+seg(c.str("id")), nil, c.pick(append(fieldNames(metricFields()), "name")...)))
			},
		},
		removal{tool: "delete_metric", title: "Delete a metric", kind: "metric", scope: "experiments:write", path: "/metrics", key: "metrics", listTool: "list_metrics",
			lost: "Experiments that use it lose its results."}.Tool(),

		{
			Name: "list_namespaces", Title: "List namespaces", Scope: "experiments:read", Access: accessRead,
			Description: "Namespaces: they keep a person in only one of a set of experiments. Each experiment has a slice from 0 to 100.", Run: get("/namespaces"),
		},
		{
			Name: "create_namespace", Title: "Create a namespace", Scope: "experiments:write", Access: accessWrite,
			Description: "Create a namespace for experiments that must not mix.",
			Input:       obj(req("key", str("Key.")), opt("name", str("Name.")), opt("description", str("Description."))),
			Run:         func(c *Call) (any, error) { return reply(c.api("POST", "/namespaces", nil, c.args)) },
		},
		removal{tool: "delete_namespace", title: "Delete a namespace", kind: "namespace", scope: "experiments:write", path: "/namespaces", key: "namespaces", listTool: "list_namespaces",
			lost: "Its experiments stop excluding one another.",
			guard: func(c *Call, item map[string]any) error {
				if a, _ := item["allocations"].(map[string]any); len(a) > 0 {
					return c.need("flags:release")
				}
				return nil
			}}.Tool(),
	}
}

func checkMetric(m map[string]any) error {
	kind, _ := m["type"].(string)
	event, _ := m["event_name"].(string)
	steps, _ := m["funnel_steps"].([]any)
	missing := ""
	switch {
	case kind == "funnel" && len(steps) < 2:
		missing = "funnel_steps, 2 or more"
	case kind != "funnel" && strings.TrimSpace(event) == "":
		missing = "event_name"
	case kind == "ratio" && (m["denominator_event"] == nil || m["denominator_event"] == ""):
		missing = "denominator_event"
	}
	if missing != "" {
		if kind == "" {
			kind = "binomial"
		}
		return fail("invalid_arguments", "a "+kind+" metric needs "+missing, "")
	}
	return nil
}

func experimentHas(e map[string]any, key string) error {
	keys := []string{}
	variants, _ := e["variants"].([]any)
	for _, v := range variants {
		k, _ := v.(map[string]any)["key"].(string)
		if k == key {
			return nil
		}
		keys = append(keys, k)
	}
	return fail("invalid_arguments", "the experiment has no variant "+key, "It has: "+strings.Join(keys, ", ")+".")
}

func createExperiment(c *Call) (any, error) {
	env, err := c.environment(c.str("environment"), false)
	if err != nil {
		return nil, err
	}
	f, err := c.flagRef(c.str("flag"), "")
	if err != nil {
		return nil, err
	}
	known := []string{}
	for _, v := range f.Variants {
		known = append(known, v.Key)
	}
	var a struct {
		Variants []struct {
			Key, Name string
			Percent   float64
			Control   bool
		}
		Metrics []store.ExperimentMetricRef
	}
	if err := decodeArg(c.args, &a); err != nil {
		return nil, err
	}
	if !c.has("variants") {
		if f.Type != store.FlagTypeBoolean {
			return nil, fail("invalid_arguments", f.Key+" is not a boolean flag, so say its variants", "It has: "+strings.Join(known, ", ")+".")
		}
	} else {
		sum, controls := 0, 0
		variants := []store.ExperimentVariant{}
		for _, v := range a.Variants {
			if !strings.Contains(" "+strings.Join(known, " ")+" ", " "+v.Key+" ") {
				return nil, fail("invalid_arguments", f.Key+" has no variant "+v.Key, "It has: "+strings.Join(known, ", ")+".")
			}
			name := v.Name
			if name == "" {
				name = v.Key
			}
			if v.Control {
				controls++
			}
			sum += bps(v.Percent)
			variants = append(variants, store.ExperimentVariant{Key: v.Key, Name: name, IsControl: v.Control, WeightBps: bps(v.Percent)})
		}
		if len(variants) < 2 || sum != 10000 || controls != 1 {
			return nil, fail("invalid_arguments", "an experiment needs 2 or more variants that add up to 100, and exactly one with control", "")
		}
		c.args["variants"] = variants
	}
	metrics, err := c.api("GET", "/metrics", nil, nil)
	if err != nil {
		return nil, err
	}
	exists := map[string]bool{}
	list, _ := metrics["metrics"].([]any)
	for _, m := range list {
		id, _ := m.(map[string]any)["id"].(string)
		exists[id] = true
	}
	primary := 0
	for _, m := range a.Metrics {
		if !exists[m.MetricID] {
			return nil, fail("not_found", "there is no metric "+m.MetricID, "Take it from list_metrics, or create it with create_metric.")
		}
		if m.Role == "primary" {
			primary++
		}
	}
	if primary != 1 {
		return nil, fail("invalid_arguments", "an experiment needs exactly one primary metric", "")
	}

	body := c.pick("name", "hypothesis", "metrics", "variants", "min_sample_size", "min_days", "significance_level", "auto_stop_on_guardrail", "hash_attribute", "namespace_id")
	body["flag_id"], body["environment_id"] = f.ID, env.ID
	for arg, key := range map[string]string{"traffic_percent": "traffic_allocation_bps", "namespace_from_percent": "namespace_start_bps", "namespace_to_percent": "namespace_end_bps"} {
		if c.has(arg) {
			body[key] = bps(c.float(arg))
		}
	}
	if c.has("traffic_percent") && c.float("traffic_percent") <= 0 {
		return nil, fail("invalid_arguments", "traffic_percent must be above 0", "")
	}
	res, err := c.api("POST", "/experiments", nil, body)
	if err != nil {
		return nil, err
	}
	res["environment"] = env.Key
	res["next"] = "It is a draft. Start it with set_experiment_status."
	return res, nil
}
