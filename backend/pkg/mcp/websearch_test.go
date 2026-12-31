package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListToolsPagination(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "abc")
			fmt.Fprint(w, `{"result":{}}`)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "abc" {
				t.Error("缺少会话")
			}
			if req.Params["cursor"] == "next" {
				fmt.Fprint(w, `{"result":{"tools":[{"name":"b"}]}}`)
			} else {
				fmt.Fprint(w, `{"result":{"tools":[{"name":"a"}],"nextCursor":"next"}}`)
			}
		default:
			t.Error(req.Method)
		}
	}))
	defer srv.Close()
	got, err := (&MCPStreamableClient{URL: srv.URL}).ListTools(context.Background())
	if err != nil || len(got) != 2 || got[1].Name != "b" {
		t.Fatalf("%v %v", got, err)
	}
}
