package mcp

import (
	"sort"
	"strings"
)

// In compact mode a client sees a handful of tools instead of about a
// hundred: one finds tools and gives their arguments, two run them. It is for
// clients that put every tool in the context of the model.

func compactTools(sess *session) []object {
	run := obj(req("tool", str("Tool name, from find_tools.")), req("arguments", dict("The tool's arguments, as find_tools describes them.")))
	def := func(name, title, desc string, input object, read bool) object {
		return object{"name": name, "title": title, "description": desc, "inputSchema": input, "annotations": object{
			"title": title, "readOnlyHint": read, "destructiveHint": !read, "idempotentHint": read, "openWorldHint": !read,
		}}
	}
	out := []object{
		def("find_tools", "Find tools", "Find Traction tools by what they do, with their arguments. Without a query it lists every tool this connection can use. Start here.",
			obj(opt("query", str("Words, like \"funnel\", \"create flag\" or \"members\"."))), true),
		def("run_read_tool", "Run a tool that reads", "Run a tool that changes nothing.", run, true),
	}
	if !sess.readOnly {
		out = append(out, def("run_tool", "Run a tool that changes", "Run any tool, the ones that create, change or delete included.", run, false))
	}
	return out
}

// unwrap turns a call to one of the compact tools into the call it carries, or
// answers it.
func (s *Server) unwrap(sess *session, p *callParams) (object, bool) {
	bad := func(message, fix string) (object, bool) {
		return object{"content": text(encode(object{"error": fail("invalid_arguments", message, fix)})), "isError": true}, true
	}
	switch p.Name {
	case "find_tools":
		q, _ := p.Arguments["query"].(string)
		return object{"content": text(encode(s.findTools(sess, q)))}, true
	case "run_read_tool", "run_tool":
		name, _ := p.Arguments["tool"].(string)
		args, _ := p.Arguments["arguments"].(map[string]any)
		t := s.byName[name]
		if t == nil {
			return bad("there is no tool "+name, "Look for it with find_tools.")
		}
		if p.Name == "run_read_tool" && t.Access != accessRead {
			return bad(name+" changes data", "Run it with run_tool.")
		}
		if args == nil {
			args = map[string]any{}
		}
		p.Name, p.Arguments = name, args
	}
	return nil, false
}

func (s *Server) findTools(sess *session, query string) object {
	words := strings.Fields(strings.ToLower(strings.NewReplacer("_", " ", "-", " ").Replace(query)))
	if len(words) == 0 {
		sets := map[string][]string{}
		for _, t := range s.tools {
			if s.visible(sess, t) {
				sets[t.Toolset()] = append(sets[t.Toolset()], t.Name)
			}
		}
		return object{"tools": sets, "next": "Call find_tools with a query to get the arguments of a tool."}
	}
	type hit struct {
		t     *Tool
		score int
	}
	var hits []hit
	for _, t := range s.tools {
		if !s.visible(sess, t) {
			continue
		}
		score := 0
		name, title, desc := strings.ReplaceAll(t.Name, "_", " "), strings.ToLower(t.Title), strings.ToLower(t.Description)
		for _, w := range words {
			w = strings.TrimSuffix(w, "s")
			switch {
			case strings.Contains(name, w):
				score += 5
			case strings.Contains(title, w) || strings.Contains(t.Toolset(), w):
				score += 3
			case strings.Contains(desc, w):
				score++
			}
		}
		if score > 0 {
			hits = append(hits, hit{t, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	defs := []object{}
	for _, h := range hits {
		if len(defs) == 6 {
			break
		}
		defs = append(defs, h.t.definition(sess))
	}
	if len(defs) == 0 {
		return object{"tools": defs, "next": "Nothing matches. Call find_tools without a query to see every tool this connection can use."}
	}
	return object{"tools": defs}
}
