package theme

import "testing"

func TestThemeCycleAndIsolation(t *testing.T) {
	all := All()
	for i, p := range all {
		got, ok := Lookup(p.ID)
		if !ok || got != p {
			t.Fatalf("lookup %s", p.ID)
		}
		if Next(p.ID, 1) != all[(i+1)%len(all)].ID {
			t.Fatal("forward cycle")
		}
		if Next(p.ID, -1) != all[(i+len(all)-1)%len(all)].ID {
			t.Fatal("reverse cycle")
		}
	}
	all[0].ID = "changed"
	if _, ok := Lookup("neon"); !ok {
		t.Fatal("caller modified shared registry")
	}
	if _, ok := Lookup("missing"); ok {
		t.Fatal("unknown theme accepted")
	}
}
