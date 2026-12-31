package catalog

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/petasus-ai/kaas-app-catalog/internal/catalog"
	"github.com/petasus-ai/kaas-app-catalog/internal/charts"
	"github.com/petasus-ai/kaas-app-catalog/internal/templates"
)

// routed is the paths of an HTTPRoute, each as <type> <path>.
func routed(t *testing.T, route charts.Object) []string {
	t.Helper()
	var out []string
	for _, rule := range at(t, route, "spec", "rules").([]interface{}) {
		matches, _ := at(t, rule, "matches").([]interface{})
		if len(matches) == 0 {
			out = append(out, "PathPrefix /")
		}
		for _, m := range matches {
			out = append(out, at(t, m, "path", "type").(string)+" "+at(t, m, "path", "value").(string))
		}
	}
	return out
}

func TestLiteLLMRoute(t *testing.T) {
	t.Parallel()
	for _, o := range renderLiteLLM(t, "") {
		if o.Kind() == "HTTPRoute" {
			t.Errorf("the route %s, though there is no hostname", o.Name())
		}
	}
	for _, root := range []string{"", "/litellm"} {
		objs := renderLiteLLM(t, "rootPath: "+root+"\nroute: {hostname: p.example.org}")
		route := one(t, objs, "HTTPRoute")
		if got := at(t, route, "spec", "hostnames"); !reflect.DeepEqual(got, []interface{}{"p.example.org"}) {
			t.Errorf("hostnames %v", got)
		}
		if got := at(t, route, "spec", "rules", 0, "timeouts", "request"); got != "0s" {
			t.Errorf("a request may take %v", got)
		}
		paths := routed(t, route)
		for _, p := range paths {
			// The admin page, and the API for keys and models, are outside /v1. In it are the calls to
			// models, and /v1/model/info, which tells of the providers' addresses.
			path := strings.Fields(p)[1]
			if !strings.HasPrefix(path, root+"/v1/") || path == root+"/v1/" || strings.HasPrefix(path+"/", root+"/v1/model/") {
				t.Errorf("open: %s", p)
			}
		}
		if !slices.Contains(paths, "Exact "+root+"/v1/chat/completions") {
			t.Errorf("no chat among %v", paths)
		}
	}
}

func TestLLMGatewayOptions(t *testing.T) {
	t.Parallel()
	c := load(t)
	var tpl *templates.Template
	for _, v := range c.Templates {
		if strings.HasPrefix(v.Name(), "llm-gateway-") {
			tpl = v
		}
	}
	if tpl == nil {
		t.Fatal("no template llm-gateway")
	}
	const (
		public = "https://llm-gateway.c1.example.org"
		local  = "http://localhost:3000"
	)
	noGateway := templates.Values{RouteScheme: "http"}
	cases := map[string]struct {
		cluster     templates.Values
		samples     values
		routes      []string
		langfuseURL string
		hide, limit bool
		timezone    string
	}{
		"as it comes":             {catalog.SampleValues, nil, []string{"langfuse", "litellm"}, public, true, false, "UTC"},
		"no API outside":          {catalog.SampleValues, values{"publishApi": false}, []string{"langfuse"}, public, true, false, "UTC"},
		"no Langfuse outside":     {catalog.SampleValues, values{"publishLangfuse": false}, []string{"litellm"}, local, true, false, "UTC"},
		"nothing outside":         {catalog.SampleValues, values{"publishApi": false, "publishLangfuse": false}, nil, local, true, false, "UTC"},
		"no hostname":             {noGateway, nil, nil, local, true, false, "UTC"},
		"messages kept, limited":  {catalog.SampleValues, values{"hideMessages": false, "limitEgress": true}, []string{"langfuse", "litellm"}, public, false, true, "UTC"},
		"budgets on Seoul's time": {catalog.SampleValues, values{"budgetTimezone": "Asia/Seoul"}, []string{"langfuse", "litellm"}, public, true, false, "Asia/Seoul"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rendered, err := c.RenderTemplate(tpl, tc.cluster, tc.samples)
			if err != nil {
				t.Fatal(err)
			}
			var routes []string
			objs := map[string][]charts.Object{}
			for _, r := range rendered {
				objs[r.Task.Name] = r.Objects
				for _, o := range r.Objects {
					if o.Kind() == "HTTPRoute" {
						routes = append(routes, o.Name())
					}
				}
			}
			if !reflect.DeepEqual(routes, tc.routes) {
				t.Errorf("routes %v, want %v", routes, tc.routes)
			}

			web := at(t, named(objs["langfuse"], "Deployment", "langfuse"), "spec", "template", "spec", "containers", 0)
			if got := env(t, web)["NEXTAUTH_URL"]; got != tc.langfuseURL {
				t.Errorf("Langfuse's address is %v, want %s", got, tc.langfuseURL)
			}

			config := parse(t, at(t, named(objs["litellm"], "ConfigMap", "litellm"), "data", "config.yaml").(string))
			// LiteLLM asks whether it is True: the text "true" would keep the messages.
			if got := at(t, config, "litellm_settings", "turn_off_message_logging"); got != tc.hide {
				t.Errorf("turn_off_message_logging is %#v, want %v", got, tc.hide)
			}
			if got := at(t, config, "litellm_settings", "timezone"); got != tc.timezone {
				t.Errorf("budgets start again in the time zone %v, want %s", got, tc.timezone)
			}
			proxy := env(t, at(t, named(objs["litellm"], "Deployment", "litellm"), "spec", "template", "spec", "containers", 0))
			if proxy["SERVER_ROOT_PATH"] != "/litellm" {
				t.Errorf("LiteLLM is under %v", proxy["SERVER_ROOT_PATH"])
			}
			// With it, a sign-in through kubectl port-forward ends at the public address.
			if v, ok := proxy["PROXY_BASE_URL"]; ok {
				t.Errorf("LiteLLM is told the address %v", v)
			}
			if limited := named(objs["litellm"], "NetworkPolicy", "litellm") != nil; limited != tc.limit {
				t.Errorf("a limit on connections: %v, want %v", limited, tc.limit)
			}
			if named(objs["litellm"], "Secret", "litellm-registration-key") == nil {
				t.Error("no key for registering models")
			}
			if named(objs["litellm"], "Secret", "litellm-management-key") == nil {
				t.Error("no key for the workspaces' API keys")
			}
		})
	}
}

// The number of LiteLLM's pods is the user's choice, as far as the database has connections.
func TestLLMGatewayPods(t *testing.T) {
	t.Parallel()
	c := load(t)
	var tpl *templates.Template
	for _, v := range c.Templates {
		if strings.HasPrefix(v.Name(), "llm-gateway-") {
			tpl = v
		}
	}
	if tpl == nil {
		t.Fatal("no template llm-gateway")
	}
	for _, tc := range []struct {
		samples values
		want    string
	}{
		{nil, "2 4"},
		{values{"gatewayMin": 3, "gatewayMax": 3}, "3 3"},
		// The most that the parameter takes: the chart refuses more than the database has connections for.
		{values{"gatewayMin": 1, "gatewayMax": 9}, "1 9"},
	} {
		rendered, err := c.RenderTemplate(tpl, catalog.SampleValues, tc.samples)
		if err != nil {
			t.Errorf("%v: %v", tc.samples, err)
			continue
		}
		var pods, connections string
		for _, r := range rendered {
			for _, o := range r.Objects {
				switch {
				case o.Kind() == "HorizontalPodAutoscaler":
					pods = fmt.Sprint(at(t, o, "spec", "minReplicas"), " ", at(t, o, "spec", "maxReplicas"))
				case o.Kind() == "Cluster" && r.Task.Name == "gatewaydb":
					connections = fmt.Sprint(at(t, o, "spec", "postgresql", "parameters", "max_connections"))
				}
			}
		}
		if pods != tc.want || connections != "220" {
			t.Errorf("%v: %s pods, want %s; a database with %s connections", tc.samples, pods, tc.want, connections)
		}
	}
}

// How many servers of Valkey there are, and how much space the two databases have, are the user's choice.
// Langfuse and LiteLLM ask the same Valkey either way.
func TestLLMGatewayStores(t *testing.T) {
	t.Parallel()
	c := load(t)
	var tpl *templates.Template
	for _, v := range c.Templates {
		if strings.HasPrefix(v.Name(), "llm-gateway-") {
			tpl = v
		}
	}
	if tpl == nil {
		t.Fatal("no template llm-gateway")
	}
	for _, tc := range []struct {
		samples values
		valkey  string
		space   string
		traces  string
	}{
		{nil, "3", "8Gi", "8Gi"},
		{values{"valkeyReplicas": 1}, "1", "8Gi", "8Gi"},
		{values{"gatewayDbStorage": "50Gi"}, "3", "50Gi", "8Gi"},
		{values{"traceDbStorage": "16Gi"}, "3", "8Gi", "16Gi"},
	} {
		rendered, err := c.RenderTemplate(tpl, catalog.SampleValues, tc.samples)
		if err != nil {
			t.Errorf("%v: %v", tc.samples, err)
			continue
		}
		var servers, gateway, traces string
		for _, r := range rendered {
			for _, o := range r.Objects {
				switch {
				case r.Task.Name == "valkey" && o.Kind() == "StatefulSet":
					servers = fmt.Sprint(at(t, o, "spec", "replicas"))
					if o.Name() != "valkey" {
						t.Errorf("Valkey is %s: an upgrade would leave the volume behind", o.Name())
					}
				case r.Task.Name == "gatewaydb" && o.Kind() == "Cluster":
					gateway = fmt.Sprint(at(t, o, "spec", "storage", "size"))
				case r.Task.Name == "tracedb" && o.Kind() == "Cluster":
					traces = fmt.Sprint(at(t, o, "spec", "storage", "size"))
				}
			}
		}
		if servers != tc.valkey || gateway != tc.space || traces != tc.traces {
			t.Errorf("%v: %s servers of Valkey, want %s; LiteLLM's database has %s, want %s; Langfuse's %s, want %s", tc.samples, servers, tc.valkey, gateway, tc.space, traces, tc.traces)
		}
	}
}

// LiteLLM's admin page has no public address in the agent builder either: its one route is Langflow's.
func TestAgentBuilderRoute(t *testing.T) {
	t.Parallel()
	c := load(t)
	var tpl *templates.Template
	for _, v := range c.Templates {
		if strings.HasPrefix(v.Name(), "agent-builder-") {
			tpl = v
		}
	}
	if tpl == nil {
		t.Fatal("no template agent-builder")
	}
	rendered, err := c.RenderTemplate(tpl, catalog.SampleValues, nil)
	if err != nil {
		t.Fatal(err)
	}
	var backends []string
	for _, r := range rendered {
		for _, o := range r.Objects {
			if o.Kind() != "HTTPRoute" {
				continue
			}
			for _, rule := range at(t, o, "spec", "rules").([]interface{}) {
				for _, b := range at(t, rule, "backendRefs").([]interface{}) {
					backends = append(backends, at(t, b, "name").(string))
				}
			}
		}
		if r.Task.Name == "litellm" {
			proxy := env(t, at(t, named(r.Objects, "Deployment", "litellm"), "spec", "template", "spec", "containers", 0))
			if v, ok := proxy["PROXY_BASE_URL"]; ok {
				t.Errorf("LiteLLM is told the address %v", v)
			}
		}
	}
	if !reflect.DeepEqual(backends, []string{"langflow"}) {
		t.Errorf("the routes lead to %v, not to Langflow alone", backends)
	}
}

// env is the variables of a container that have a value of their own.
func env(t *testing.T, c interface{}) values {
	t.Helper()
	out := values{}
	for _, e := range at(t, c, "env").([]interface{}) {
		if v := at(t, e, "value"); v != nil {
			out[at(t, e, "name").(string)] = v
		}
	}
	return out
}
