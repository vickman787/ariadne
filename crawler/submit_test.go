package main

import (
	"strings"
	"testing"
)

func TestDryRunRecords(t *testing.T) {
	d := &dryRunSubmitter{}
	if err := d.Upsert("gno.land/p/x/v0", "package", "chain,strings", "", 7); err != nil {
		t.Fatal(err)
	}
	if err := d.SetSyncedBlock(99); err != nil {
		t.Fatal(err)
	}
	s := d.String()
	for _, want := range []string{
		`Upsert("gno.land/p/x/v0", "package", "chain,strings", "", "7")`,
		`SetSyncedBlock("99")`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("dry-run output missing %q, got:\n%s", want, s)
		}
	}
}
