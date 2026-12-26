package dockerx

import (
	"strings"
	"testing"
)

func TestConsumePullStreamAggregatesLayers(t *testing.T) {
	stream := strings.Join([]string{
		`{"status":"Pulling from library/alpine","id":"latest"}`,
		`{"status":"Pulling fs layer","id":"aaa"}`,
		`{"status":"Downloading","id":"aaa","progressDetail":{"current":50,"total":100}}`,
		`{"status":"Downloading","id":"bbb","progressDetail":{"current":10,"total":40}}`,
		`{"status":"Download complete","id":"aaa"}`,
		`{"status":"Pull complete","id":"bbb","progressDetail":{"current":40,"total":40}}`,
		`{"status":"Status: Downloaded newer image"}`,
	}, "\n")
	var last PullProgress
	if err := consumePullStream(strings.NewReader(stream), func(p PullProgress) { last = p }); err != nil {
		t.Fatal(err)
	}
	if last.Current != 140 || last.Total != 140 {
		t.Fatalf("last = %+v, want 140/140", last)
	}
}

func TestConsumePullStreamReturnsError(t *testing.T) {
	stream := `{"errorDetail":{"message":"pull access denied"},"error":"pull access denied"}`
	if err := consumePullStream(strings.NewReader(stream), nil); err == nil {
		t.Fatal("expected error")
	}
}
