package diagnostics

import "testing"

func TestReportCounts(t *testing.T) {
	report := Report{Items: []Check{
		{ID: "a", Severity: SeverityError},
		{ID: "b", Severity: SeverityWarning},
		{ID: "c", Severity: SeverityWarning},
		{ID: "d", Severity: SeverityInfo},
	}}
	got := report.Counts()
	if got[SeverityError] != 1 || got[SeverityWarning] != 2 || got[SeverityInfo] != 1 {
		t.Fatalf("Counts() = %#v", got)
	}
}

func TestSeverityRank(t *testing.T) {
	if severityRank(SeverityError) >= severityRank(SeverityWarning) {
		t.Fatal("error should outrank warning (lower rank value is more severe)")
	}
	if severityRank(SeverityWarning) >= severityRank(SeverityInfo) {
		t.Fatal("warning should outrank info (lower rank value is more severe)")
	}
}
