package mcp

import (
	"fmt"
	"strings"

	"github.com/traction-analytics/traction/internal/store"
)

func settingFields() []field {
	return []field{
		opt("timezone", str("Time zone of every report, like America/Sao_Paulo.")), opt("week_start", enum("First day of the week.", "monday", "sunday")),
		opt("persistence_mode", enum(`"cookieless" stores nothing in the browser; "localStorage" remembers people between visits.`, "cookieless", "localStorage")),
		opt("autocapture", boo("Record clicks without code.")), opt("ignored_ips", str("IPs to leave out, separated by commas.")),
		opt("replay_sample_percent", percent("Share of sessions to record.")), opt("replay_errors_only", boo("Record only sessions with errors.")),
		opt("mask_text_selectors", str("CSS selectors whose text is hidden in replays.")), opt("block_selectors", str("CSS selectors left out of replays.")),
		opt("capture_console", boo("Record the console in replays.")), opt("capture_network", boo("Record network requests in replays.")),
		opt("test_account_filters", propertyFilters()), opt("path_cleaning_rules", arr("Turn URLs with ids into one path each. Give all of them.", obj(
			req("regex", str("Regular expression.")), req("alias", str("What it becomes, like /user/:id."))))),
	}
}

func projectTools() []*Tool {
	keys := func(kind string, m map[string]any) object {
		return object{kind: m["name"], "id": m["id"], "public_write_key": m["public_write_key"], "secret_key": m["secret_api_key"]}
	}
	return []*Tool{
		{
			Name: "get_project", Title: "Open a project", Scope: "project:read", Access: accessRead,
			Description: "A project's settings, environments and public keys.",
			Run: func(c *Call) (any, error) {
				settings, err := c.api("GET", "/settings", nil, nil)
				if err != nil {
					return nil, err
				}
				envs, err := c.api("GET", "/environments", nil, nil)
				if err != nil {
					return nil, err
				}
				return object{"details": projectList([]store.Project{*c.project})[0], "settings": settings["settings"], "environments": envs["environments"], "url": c.link("")}, nil
			},
		},
		{
			Name: "create_project", Title: "Create a project", Scope: "project:write", Access: accessWrite, Reach: onOrg,
			Description: "Create a project for a site or app. The answer has the public key the SDK needs; the setup guide says how to install it.",
			Input: obj(req("name", str("Name.")), opt("allowed_domains", str("Domains that may send events, separated by commas. Empty is any.")),
				opt("replay_enabled", boo("Record sessions. Default true."))),
			Run: func(c *Call) (any, error) { return reply(c.org("POST", "/projects", c.args)) },
		},
		{
			Name: "update_project", Title: "Change a project", Scope: "project:write", Access: accessWrite, Idempotent: true,
			Description: "Change a project's name, allowed domains, session recording or settings. Only what you give changes; lists are replaced whole.",
			Input: obj(append([]field{opt("name", str("Name.")), opt("allowed_domains", str("Domains that may send events, separated by commas. A wrong list stops events.")),
				opt("replay_enabled", boo("Record sessions."))}, settingFields()...)...),
			Run: updateProject,
		},
		{
			Name: "set_data_retention", Title: "Set how long data is kept", Scope: "project:write", Access: accessDestructive, Idempotent: true,
			Description: "Set how many days a project keeps events and replays. What is older is deleted for good.",
			Input:       obj(req("days", whole("Days to keep. 0 follows the server's own limit.", 0, 3650))),
			Confirm: func(c *Call) (string, error) {
				res, err := c.api("GET", "/settings", nil, nil)
				if err != nil {
					return "", err
				}
				settings, _ := res["settings"].(map[string]any)
				return fmt.Sprintf("Keep the events and replays of %s for %d days (now %v; 0 follows the server's limit)? What is older is deleted for good at the next cleanup.", c.project.Name, c.integer("days"), settings["retention_days"]), nil
			},
			Run: func(c *Call) (any, error) {
				return saveSettings(c, map[string]any{"retention_days": c.integer("days")})
			},
		},
		{
			Name: "delete_project", Title: "Delete a project", Scope: "project:delete", Access: accessDestructive, Idempotent: true,
			Description: "Delete a project with all its events, people, replays, flags and everything else. It cannot be undone.",
			Input:       obj(req("name", str("Name of the project, exactly, to be sure it is the right one."))),
			Confirm: func(c *Call) (string, error) {
				if c.str("name") != c.project.Name {
					return "", fail("invalid_arguments", "name does not match the project, which is "+c.project.Name, "")
				}
				return fmt.Sprintf("Delete the project %q with ALL its data: events, people, replays, flags, experiments, errors and surveys? Apps that use its flags fall back to their own defaults. It cannot be undone.", c.project.Name), nil
			},
			Run: func(c *Call) (any, error) {
				if c.str("name") != c.project.Name {
					return nil, fail("invalid_arguments", "name does not match the project, which is "+c.project.Name, "")
				}
				if _, err := c.api("DELETE", "", nil, nil); err != nil {
					return nil, err
				}
				return object{"deleted": c.project.Name}, nil
			},
		},
		{
			Name: "create_environment", Title: "Create an environment", Scope: "project:write", Access: accessWrite,
			Description: "Create an environment, with its own keys and flag states. Every flag starts off in it.",
			Input:       obj(req("key", str("Key, like preview.")), opt("name", str("Name."))),
			Run:         func(c *Call) (any, error) { return reply(c.api("POST", "/environments", nil, c.args)) },
		},
		{
			Name: "send_test_event", Title: "Send a test event", Scope: "project:write", Access: accessWrite,
			Description: "Send one page view and one test_event_verified, to see that the project receives events. They count in the reports.",
			Run:         func(c *Call) (any, error) { return reply(c.api("POST", "/test-event", nil, object{})) },
		},
		{
			Name: "create_demo_project", Title: "Create the demo project", Scope: "project:write", Access: accessDestructive, Reach: onOrg,
			Description: "Create a project full of made-up data, to try things without touching real data. It replaces the demo project that exists.",
			Confirm: func(c *Call) (string, error) {
				return "Create a demo project in " + c.sess.org.Name + "? If there is one already, it is deleted with what was changed in it.", nil
			},
			Run: func(c *Call) (any, error) { return reply(c.org("POST", "/demo-project", object{})) },
		},
		{
			Name: "reveal_keys", Title: "Reveal secret keys", Scope: "keys:read", Access: accessRead,
			Description: "The project's secret keys and those of its environments. They stay in this conversation, so ask for them only when they are going straight into a server's settings.",
			Run: func(c *Call) (any, error) {
				res, err := c.api("GET", "/environments", nil, nil)
				if err != nil {
					return nil, err
				}
				envs := []object{}
				list, _ := res["environments"].([]any)
				for _, e := range list {
					envs = append(envs, keys("environment", e.(map[string]any)))
				}
				return object{"secret_key": c.project.SecretAPIKey, "environments": envs}, nil
			},
		},
		{
			Name: "rotate_keys", Title: "Replace API keys", Scope: "keys:write", Access: accessDestructive,
			Description: "Replace the public and secret keys of the project, or of one environment. The old ones stop at once.",
			Input:       obj(opt("environment", str("Environment key. Leave it out for the project's own keys, which production uses."))),
			Confirm: func(c *Call) (string, error) {
				what := "of " + c.project.Name + ", which production uses"
				if c.str("environment") != "" {
					e, err := c.environment(c.str("environment"), true)
					if err != nil {
						return "", err
					}
					what = "of the environment " + e.Key + " of " + c.project.Name
				}
				return "Replace the API keys " + what + "? The old ones stop at once: every site, app and server that uses them stops sending events and reading flags until it gets the new ones.", nil
			},
			Run: func(c *Call) (any, error) {
				if c.str("environment") == "" {
					res, err := c.api("POST", "/rotate-keys", nil, object{})
					if err != nil {
						return nil, err
					}
					p, _ := res["project"].(map[string]any)
					return keys("project_name", p), nil
				}
				e, err := c.environment(c.str("environment"), true)
				if err != nil {
					return nil, err
				}
				res, err := c.api("POST", "/environments/"+seg(e.ID)+"/rotate-keys", nil, object{})
				if err != nil {
					return nil, err
				}
				env, _ := res["environment"].(map[string]any)
				return keys("environment", env), nil
			},
		},

		{
			Name: "list_alerts", Title: "List alerts", Scope: "webhooks:read", Access: accessRead,
			Description: "Where alerts go (Slack, Discord or any address), for what, and whether the last one arrived.", Run: get("/webhooks"),
		},
		{
			Name: "create_alert", Title: "Create an alert", Scope: "webhooks:write", Access: accessDestructive, OpenWorld: true,
			Description: "Send alerts to Slack, Discord or any address when something happens. Data leaves Traction, so a person confirms the address.",
			Input: obj(append([]field{req("url", str("Address that receives it.")), req("events", alertEvents()), opt("name", str("Name."))},
				opt("format", enum(`Default "json".`, "json", "slack", "discord")), opt("secret", str("Signs what is sent, for the json format.")), opt("enabled", boo("Default true.")))...),
			Confirm: func(c *Call) (string, error) {
				if err := checkURL(c); err != nil {
					return "", err
				}
				return fmt.Sprintf("Send alerts about %s from %s to %s? What they say leaves Traction.", alertNames(c), c.project.Name, c.str("url")), nil
			},
			Run: func(c *Call) (any, error) {
				if err := checkURL(c); err != nil {
					return nil, err
				}
				body := c.pick("url", "events", "name", "format", "secret", "enabled")
				if !c.has("enabled") {
					body["enabled"] = true
				}
				return reply(c.api("POST", "/webhooks", nil, body))
			},
		},
		{
			Name: "update_alert", Title: "Change an alert", Scope: "webhooks:write", Access: accessWrite, Idempotent: true,
			Description: "Rename an alert, choose what it is for, or turn it on or off. To send it to another address, create a new one.",
			Input:       obj(req("id", str("Alert id.")), opt("name", str("Name.")), opt("events", alertEvents()), opt("enabled", boo("On or off."))),
			Run: func(c *Call) (any, error) {
				return reply(c.api("PATCH", "/webhooks/"+seg(c.str("id")), nil, c.pick("name", "events", "enabled")))
			},
		},
		removal{tool: "delete_alert", title: "Delete an alert", kind: "alert", scope: "webhooks:write", path: "/webhooks", key: "webhooks", listTool: "list_alerts",
			lost: "Nothing more is sent to its address."}.Tool(),
		{
			Name: "test_alert", Title: "Send a test alert", Scope: "webhooks:write", Access: accessWrite, OpenWorld: true,
			Description: "Send a test message to an alert's address, and say whether it arrived.",
			Input:       obj(req("id", str("Alert id."))),
			Run: func(c *Call) (any, error) {
				return reply(c.api("POST", "/webhooks/"+seg(c.str("id"))+"/test", nil, object{}))
			},
		},
	}
}

func alertEvents() object {
	return arr("What to send alerts about.", enum("Event.", "error.created", "flag.created", "flag.updated", "experiment.guardrail", "experiment.shipped", "survey.response"))
}

func alertNames(c *Call) string {
	events, _ := c.args["events"].([]any)
	out := []string{}
	for _, e := range events {
		out = append(out, fmt.Sprint(e))
	}
	if len(out) == 0 {
		return "everything"
	}
	return strings.Join(out, ", ")
}

func checkURL(c *Call) error {
	if u := c.str("url"); !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return fail("invalid_arguments", "url must start with https://", "")
	}
	return nil
}

func updateProject(c *Call) (any, error) {
	out := object{}
	if body := c.pick("name", "allowed_domains", "replay_enabled"); len(body) > 0 {
		res, err := c.api("PATCH", "", nil, body)
		if err != nil {
			return nil, err
		}
		out["details"] = res["project"]
	}
	if changes := c.pick(fieldNames(settingFields())...); len(changes) > 0 {
		if v, ok := changes["replay_sample_percent"]; ok && v != nil {
			delete(changes, "replay_sample_percent")
			changes["replay_sample_rate"] = c.float("replay_sample_percent") / 100
		}
		res, err := saveSettings(c, changes)
		if err != nil {
			return nil, err
		}
		out["settings"] = res["settings"]
	}
	if len(out) == 0 {
		return nil, fail("invalid_arguments", "say what to change", "")
	}
	return out, nil
}

// saveSettings changes some settings of a project; the API takes all of them.
func saveSettings(c *Call, changes map[string]any) (map[string]any, error) {
	res, err := c.api("GET", "/settings", nil, nil)
	if err != nil {
		return nil, err
	}
	settings, _ := res["settings"].(map[string]any)
	if settings == nil {
		return nil, fmt.Errorf("the settings have no body")
	}
	for k, v := range changes {
		settings[k] = v
	}
	return c.api("PUT", "/settings", nil, settings)
}

func organizationTools() []*Tool {
	member := func(c *Call, email string) (map[string]any, error) {
		res, err := c.org("GET", "/members", nil)
		if err != nil {
			return nil, err
		}
		list, _ := res["members"].([]any)
		for _, m := range list {
			m := m.(map[string]any)
			if e, _ := m["email"].(string); strings.EqualFold(e, email) {
				return m, nil
			}
		}
		return nil, nil
	}
	proxy := func(c *Call) (map[string]any, error) {
		res, err := c.org("GET", "/proxies", nil)
		if err != nil {
			return nil, err
		}
		list, _ := res["proxies"].([]any)
		for _, p := range list {
			if m := p.(map[string]any); m["id"] == c.str("id") {
				return m, nil
			}
		}
		return nil, fail("not_found", "there is no proxy domain "+c.str("id"), "Take the id from list_proxy_domains.")
	}
	return []*Tool{
		{
			Name: "list_members", Title: "List members", Scope: "members:read", Access: accessRead, Reach: onOrg,
			Description: "People of the organization and their roles: viewer, member, admin or owner.",
			Run:         func(c *Call) (any, error) { return reply(c.org("GET", "/members", nil)) },
		},
		{
			Name: "set_member", Title: "Add a member or change a role", Scope: "members:write", Access: accessDestructive, Reach: onOrg, Idempotent: true,
			Description: "Give a person a role in the organization. They need a Traction account already. A viewer only looks, a member works on everything of a project, an admin also changes settings and members.",
			Input:       obj(req("email", str("Email of their account.")), req("role", enum("Role.", "viewer", "member", "admin", "owner"))),
			Confirm: func(c *Call) (string, error) {
				m, err := member(c, c.str("email"))
				if err != nil {
					return "", err
				}
				if m == nil {
					return fmt.Sprintf("Add %s to %s as %s? They will see the data of every project.", c.str("email"), c.sess.org.Name, c.str("role")), nil
				}
				return fmt.Sprintf("Change the role of %s in %s from %v to %s?", c.str("email"), c.sess.org.Name, m["role"], c.str("role")), nil
			},
			Run: func(c *Call) (any, error) { return reply(c.org("POST", "/members", c.args)) },
		},
		{
			Name: "remove_member", Title: "Remove a member", Scope: "members:write", Access: accessDestructive, Reach: onOrg, Idempotent: true,
			Description: "Take a person out of the organization. Their connected agents stop too.",
			Input:       obj(req("email", str("Email."))),
			Confirm: func(c *Call) (string, error) {
				m, err := member(c, c.str("email"))
				if err != nil {
					return "", err
				}
				if m == nil {
					return "", fail("not_found", c.str("email")+" is not in "+c.sess.org.Name, "See list_members.")
				}
				return fmt.Sprintf("Remove %s (%v) from %s? They lose access at once, and so do the agents they connected.", c.str("email"), m["role"], c.sess.org.Name), nil
			},
			Run: func(c *Call) (any, error) {
				m, err := member(c, c.str("email"))
				if err != nil {
					return nil, err
				}
				if m == nil {
					return nil, fail("not_found", c.str("email")+" is not in "+c.sess.org.Name, "See list_members.")
				}
				id, _ := m["user_id"].(string)
				if _, err := c.org("DELETE", "/members/"+seg(id), nil); err != nil {
					return nil, err
				}
				return object{"removed": c.str("email")}, nil
			},
		},

		{
			Name: "list_proxy_domains", Title: "List proxy domains", Scope: "domains:read", Access: accessRead, Reach: onOrg,
			Description: "Your own domains that receive events in place of Traction's, with the DNS record each one needs and whether it works.",
			Run:         func(c *Call) (any, error) { return reply(c.org("GET", "/proxies", nil)) },
		},
		{
			Name: "create_proxy_domain", Title: "Add a proxy domain", Scope: "domains:write", Access: accessWrite, Reach: onOrg,
			Description: "Add a domain like t.example.com to receive events, so ad blockers lose fewer of them. The answer has the DNS record to create; then call verify_proxy_domain.",
			Input:       obj(req("domain", str("Domain."))),
			Run:         func(c *Call) (any, error) { return reply(c.org("POST", "/proxies", c.args)) },
		},
		{
			Name: "verify_proxy_domain", Title: "Check a proxy domain", Scope: "domains:write", Access: accessWrite, Reach: onOrg, Idempotent: true,
			Description: "Check a proxy domain's DNS record, and turn the domain on when it is right.",
			Input:       obj(req("id", str("Proxy domain id."))),
			Run: func(c *Call) (any, error) {
				return reply(c.org("POST", "/proxies/"+seg(c.str("id"))+"/verify", object{}))
			},
		},
		{
			Name: "delete_proxy_domain", Title: "Delete a proxy domain", Scope: "domains:write", Access: accessDestructive, Reach: onOrg, Idempotent: true,
			Description: "Delete a proxy domain. Sites that send events through it stop sending.",
			Input:       obj(req("id", str("Proxy domain id."))),
			Confirm: func(c *Call) (string, error) {
				p, err := proxy(c)
				if err != nil {
					return "", err
				}
				return fmt.Sprintf("Delete the proxy domain %v? Sites that send events through it stop sending at once.", p["domain"]), nil
			},
			Run: func(c *Call) (any, error) {
				p, err := proxy(c)
				if err != nil {
					return nil, err
				}
				if _, err := c.org("DELETE", "/proxies/"+seg(c.str("id")), nil); err != nil {
					return nil, err
				}
				return object{"deleted": p["domain"]}, nil
			},
		},

		{
			Name: "get_usage", Title: "Read usage", Scope: "billing:read", Access: accessRead, Reach: onOrg,
			Description: "Events and replays this month against the plan's limits, and the number of projects.",
			Run:         func(c *Call) (any, error) { return reply(c.org("GET", "/usage", nil)) },
		},
		{
			Name: "list_plans", Title: "List plans", Scope: "billing:read", Access: accessRead, Reach: onOrg,
			Description: "Plans with their prices and limits.",
			Run:         func(c *Call) (any, error) { return reply(c.request("GET", "/api/billing/plans", nil, nil)) },
		},
		{
			Name: "create_billing_link", Title: "Create a billing link", Scope: "billing:write", Access: accessWrite, Reach: onOrg, OpenWorld: true,
			Description: "A link for a person to subscribe to a plan, or to manage the card and invoices. Nothing is charged until they finish there. Give them the link; do not open it.",
			Input: obj(req("kind", enum(`"checkout" subscribes to a plan, "portal" manages what exists.`, "checkout", "portal")), opt("plan", str("Plan id, from list_plans, for checkout.")),
				opt("interval", enum("For checkout. Default monthly.", "monthly", "yearly"))),
			Run: func(c *Call) (any, error) {
				if c.str("kind") == "portal" {
					return reply(c.request("POST", "/api/billing/portal", nil, object{"org_id": c.sess.org.ID}))
				}
				if c.str("plan") == "" {
					return nil, fail("invalid_arguments", "checkout needs a plan", "See list_plans.")
				}
				return reply(c.request("POST", "/api/billing/checkout", nil, object{"org_id": c.sess.org.ID, "plan": c.str("plan"), "interval": c.str("interval")}))
			},
		},

		{
			Name: "backup_server", Title: "Back up the server", Scope: "maintenance:write", Access: accessWrite, Reach: onOrg,
			Description: "Write a copy of the whole database on the server's disk, and say where.",
			Run:         func(c *Call) (any, error) { return reply(c.org("POST", "/maintenance/backup", object{})) },
		},
		{
			Name: "prune_old_data", Title: "Delete old data now", Scope: "maintenance:write", Access: accessDestructive, Reach: onOrg, Idempotent: true,
			Description: "Delete now the events and replays older than each project keeps, on the whole server. It happens by itself every day anyway.",
			Confirm: func(c *Call) (string, error) {
				return "Delete now every event and replay older than each project's retention, on the whole server? It cannot be undone.", nil
			},
			Run: func(c *Call) (any, error) { return reply(c.org("POST", "/maintenance/prune", object{})) },
		},
	}
}
