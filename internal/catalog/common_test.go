package catalog

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseCommonPackages(t *testing.T) {
	in := "\ufeff# comment\n\nluci-app-passwall\n  dae  \nluci-app-passwall\nbash\n"
	got, err := ParseCommonPackages(strings.NewReader(in))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"luci-app-passwall", "dae", "bash"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseCommonPackagesInvalid(t *testing.T) {
	_, err := ParseCommonPackages(strings.NewReader("bash\nbad name\n"))
	if err == nil || !strings.Contains(err.Error(), "第 2 行") {
		t.Fatalf("expected line 2 error, got %v", err)
	}
}
