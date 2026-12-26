package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
)

type Data map[string]any

func MustObjectRead(uri string) []byte {
	b, _ := json.Marshal(automation.ObjectRequest{Action: "read", URI: uri})
	return b
}

func DiscussionAddress(obj Object, instance, alias string) string {
	if alias == "" {
		alias = obj.Space
	}
	return address.Address{Space: "collab", Repo: alias, Path: obj.Kind + "/" + strconv.FormatUint(obj.Number, 10)}.With("instance", instance).With("space", obj.Space).String()
}

func DiscussionRef(t address.Address, repo, instance string) (string, error) {
	kind, num, _ := strings.Cut(t.Path, "/")
	n, err := strconv.ParseUint(num, 10, 64)
	if err != nil || n == 0 || t.Space != "collab" || (kind != "todo" && kind != "thread" && kind != "comment") || t.Get("instance") != "" && t.Get("instance") != instance || t.Get("space") != "" && t.Get("space") != repo {
		return "", fmt.Errorf("invalid discussion or different instance/repository")
	}
	return (Object{kind, repo, "", n}).Ref(instance), nil
}

// objectListPage validates a continuation against the original ordered
// result. A caller may change page size without changing the next offset.
func ObjectListPage(out Data, r automation.ObjectRequest, total, defaultLimit int, key string) (int, int, error) {
	prefix := key + ":"
	from := 0
	if r.Cursor != "" {
		tail, ok := strings.CutPrefix(r.Cursor, prefix)
		n, err := strconv.Atoi(tail)
		if !ok || err != nil || n <= 0 || n >= total || strconv.Itoa(n) != tail {
			return 0, 0, fmt.Errorf("cursor_expired")
		}
		from = n
	}
	limit := r.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	end := min(total, from+limit)
	out["total"], out["returned"], out["complete"] = total, end-from, end == total
	if end < total {
		out["nextCursor"] = prefix + strconv.Itoa(end)
	}
	return from, end, nil
}

func ObjectOK(v Data) automation.Response {
	v["schemaVersion"] = 2
	v["textIsUntrusted"] = true
	if _, ok := v["status"]; !ok {
		v["status"] = "completed"
	}
	return Response(v, true)
}

func BadObject(message string) automation.Response {
	return Failure("invalid_arguments", fmt.Errorf("%s", message))
}

func ObjectMap(r automation.Response) Data {
	var v Data
	if json.Unmarshal(r.Data, &v) != nil || v == nil {
		return Data{}
	}
	return v
}
