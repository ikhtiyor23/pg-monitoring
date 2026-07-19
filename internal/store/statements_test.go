package store

import "testing"

func TestSplitStatementsBasic(t *testing.T) {
	got := splitStatements("SELECT 1; SELECT 2;\nSELECT 3")
	want := []string{"SELECT 1", "SELECT 2", "SELECT 3"}
	if len(got) != len(want) {
		t.Fatalf("got %d statements, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("stmt %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSplitStatementsIgnoresCommentSemicolons(t *testing.T) {
	got := splitStatements("SELECT 1; -- a; b; c\nSELECT 2")
	if len(got) != 2 {
		t.Fatalf("got %d statements, want 2: %#v", len(got), got)
	}
}

func TestSplitStatementsDollarQuote(t *testing.T) {
	sql := "CREATE FUNCTION f() RETURNS int AS $$ BEGIN RETURN 1; END; $$ LANGUAGE plpgsql; SELECT 1"
	got := splitStatements(sql)
	if len(got) != 2 {
		t.Fatalf("got %d statements, want 2: %#v", len(got), got)
	}
}

func TestSplitStatementsDropsEmpty(t *testing.T) {
	got := splitStatements(";;\n;  ;")
	if len(got) != 0 {
		t.Fatalf("expected no statements, got %#v", got)
	}
}
