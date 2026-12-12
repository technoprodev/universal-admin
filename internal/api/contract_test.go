package api_test

import (
	"bytes"
	"os"
	"regexp"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The contract (contract.json) is the one description of the API that both
// sides test against: here every response the tests get, and every body
// they send, must match it.

var contract = map[string]*jsonschema.Schema{}

func contractDef(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	if s, ok := contract[name]; ok {
		return s
	}
	raw, err := os.ReadFile("contract.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("contract.json: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("contract.json", doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile("contract.json#/$defs/" + name)
	if err != nil {
		t.Fatalf("contract.json has no usable $defs/%s: %v", name, err)
	}
	contract[name] = s
	return s
}

type route struct {
	method  string
	pattern *regexp.Regexp
	request string // "" when the route takes no body
	reply   string
}

var routes = []route{
	{"GET", regexp.MustCompile(`^/api/session$`), "", "session"},
	{"POST", regexp.MustCompile(`^/api/login$`), "loginRequest", "loginResult"},
	{"POST", regexp.MustCompile(`^/api/logout$`), "", "loginResult"},
	{"GET", regexp.MustCompile(`^/api/schema$`), "", "model"},
	{"GET", regexp.MustCompile(`^/api/databases$`), "", "databases"},
	{"GET", regexp.MustCompile(`^/api/setup$`), "", "setup"},
	{"GET", regexp.MustCompile(`^/api/stats$`), "", "stats"},
	{"GET", regexp.MustCompile(`^/api/routines$`), "", "routines"},
	{"POST", regexp.MustCompile(`^/api/load$`), "loadRequest", "loadResult"},
	{"GET", regexp.MustCompile(`^/api/people$`), "", "people"},
	{"POST", regexp.MustCompile(`^/api/people$`), "accountCreate", "people"},
	{"PATCH", regexp.MustCompile(`^/api/people/[^/]+$`), "accountChange", "people"},
	{"DELETE", regexp.MustCompile(`^/api/people/[^/]+$`), "", "people"},
	{"POST", regexp.MustCompile(`^/api/query$`), "queryRequest", "queryResult"},
	{"POST", regexp.MustCompile(`^/api/search$`), "searchRequest", "searchResult"},
	{"GET", regexp.MustCompile(`^/api/processes$`), "", "processes"},
	{"POST", regexp.MustCompile(`^/api/processes/[^/]+/stop$`), "", "stopResult"},
	{"POST", regexp.MustCompile(`^/api/(tables|views)/[^/]+/list$`), "listRequest", "listResult"},
	{"POST", regexp.MustCompile(`^/api/tables/[^/]+/rows$`), "rowData", "row"},
	{"GET", regexp.MustCompile(`^/api/tables/[^/]+/rows/[^/]+$`), "", "row"},
	{"GET", regexp.MustCompile(`^/api/tables/[^/]+/rows/[^/]+/related$`), "", "relatedCounts"},
	{"PATCH", regexp.MustCompile(`^/api/tables/[^/]+/rows/[^/]+$`), "rowData", "row"},
	{"DELETE", regexp.MustCompile(`^/api/tables/[^/]+/rows/[^/]+$`), "", "deleteResult"},
	{"POST", regexp.MustCompile(`^/api/tables/[^/]+/rows/[^/]+/files/[^/]+$`), "fileUpload", "row"},
	{"POST", regexp.MustCompile(`^/api/tables/[^/]+/bulk$`), "bulkRequest", "bulkResult"},
	{"POST", regexp.MustCompile(`^/api/tables/[^/]+/import$`), "importRequest", "importResult"},
	{"POST", regexp.MustCompile(`^/api/tables/[^/]+/empty$`), "emptyRequest", "emptyResult"},
	{"POST", regexp.MustCompile(`^/api/tables/[^/]+/counts$`), "listRequest", "countsResult"},
	{"GET", regexp.MustCompile(`^/api/tables/[^/]+/columns/[^/]+/options$`), "", "optionsResult"},
}

var databaseAPI = regexp.MustCompile(`^/[^/]+(/api/.*)$`)

// checkContract validates one exchange. Error replies (400 and up) must be
// an "error" object whatever the route.
func checkContract(t *testing.T, method, path, reqBody string, status int, respBody []byte) {
	t.Helper()
	// A database's own routes live under its path: /shop/api/schema.
	if m := databaseAPI.FindStringSubmatch(path); m != nil {
		path = m[1]
	}
	var r *route
	for i := range routes {
		if routes[i].method == method && routes[i].pattern.MatchString(path) {
			r = &routes[i]
		}
	}
	replyDef := "error"
	if status < 400 {
		if r == nil {
			t.Errorf("contract.json has nothing for %s %s", method, path)
			return
		}
		replyDef = r.reply
	}
	reply, err := jsonschema.UnmarshalJSON(bytes.NewReader(respBody))
	if err != nil {
		t.Errorf("%s %s: reply isn't JSON: %v", method, path, err)
		return
	}
	if err := contractDef(t, replyDef).Validate(reply); err != nil {
		t.Errorf("%s %s (%d): reply breaks the contract's %s:\n%v\nreply: %s", method, path, status, replyDef, err, respBody)
	}

	// Bodies that aren't JSON at all are sent on purpose to test the refusal.
	if r == nil || r.request == "" || reqBody == "" {
		return
	}
	req, err := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(reqBody)))
	if err != nil {
		return
	}
	if err := contractDef(t, r.request).Validate(req); err != nil && status < 400 {
		t.Errorf("%s %s: the server accepted a body the contract's %s refuses:\n%v\nbody: %s", method, path, r.request, err, reqBody)
	}
}

func TestContractCompiles(t *testing.T) {
	for _, r := range routes {
		contractDef(t, r.reply)
		if r.request != "" {
			contractDef(t, r.request)
		}
	}
	contractDef(t, "error")
}
