package pgstat

import "testing"

// healthyBase is a snapshot where every check passes, so tests can degrade one
// dimension at a time.
func healthyBase() HealthSnapshot {
	return HealthSnapshot{
		BlksHit:                9900,
		BlksRead:               100, // 99% cache hit
		Backends:               10,
		MaxConnections:         100, // 10% utilization
		MaxFrozenXIDAge:        10_000_000,
		AutovacuumFreezeMaxAge: 200_000_000, // 5% of the limit
		BlockedBackends:        0,
	}
}

// checkByName returns the named check from a report, failing the test if it is
// missing.
func checkByName(t *testing.T, rep HealthReport, name string) HealthCheck {
	t.Helper()
	for _, c := range rep.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("check %q not found in report", name)
	return HealthCheck{}
}

func TestHealthScorePerfect(t *testing.T) {
	rep := HealthScore(healthyBase())

	if rep.Score != 100 {
		t.Errorf("Score = %d, want 100", rep.Score)
	}
	if rep.Status != HealthOK {
		t.Errorf("Status = %q, want %q", rep.Status, HealthOK)
	}
	if len(rep.Checks) != 4 {
		t.Errorf("len(Checks) = %d, want 4", len(rep.Checks))
	}
}

func TestHealthScoreDegradations(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(*HealthSnapshot)
		check      string
		wantStatus HealthStatus
		wantScore  int
	}{
		{
			name:       "cache hit 92% warns",
			mutate:     func(s *HealthSnapshot) { s.BlksHit, s.BlksRead = 9200, 800 },
			check:      "cache_hit_ratio",
			wantStatus: HealthWarn,
			wantScore:  100 - warnPenalty,
		},
		{
			name:       "cache hit 80% is critical",
			mutate:     func(s *HealthSnapshot) { s.BlksHit, s.BlksRead = 8000, 2000 },
			check:      "cache_hit_ratio",
			wantStatus: HealthCrit,
			wantScore:  100 - critPenalty,
		},
		{
			name:       "85% of max_connections warns",
			mutate:     func(s *HealthSnapshot) { s.Backends = 85 },
			check:      "connection_utilization",
			wantStatus: HealthWarn,
			wantScore:  100 - warnPenalty,
		},
		{
			name:       "95% of max_connections is critical",
			mutate:     func(s *HealthSnapshot) { s.Backends = 95 },
			check:      "connection_utilization",
			wantStatus: HealthCrit,
			wantScore:  100 - critPenalty,
		},
		{
			name:       "60% of freeze_max_age warns",
			mutate:     func(s *HealthSnapshot) { s.MaxFrozenXIDAge = 120_000_000 },
			check:      "xid_wraparound",
			wantStatus: HealthWarn,
			wantScore:  100 - warnPenalty,
		},
		{
			name:       "90% of freeze_max_age is critical",
			mutate:     func(s *HealthSnapshot) { s.MaxFrozenXIDAge = 180_000_000 },
			check:      "xid_wraparound",
			wantStatus: HealthCrit,
			wantScore:  100 - critPenalty,
		},
		{
			name:       "one blocked backend warns",
			mutate:     func(s *HealthSnapshot) { s.BlockedBackends = 1 },
			check:      "blocked_backends",
			wantStatus: HealthWarn,
			wantScore:  100 - warnPenalty,
		},
		{
			name:       "five blocked backends are critical",
			mutate:     func(s *HealthSnapshot) { s.BlockedBackends = 5 },
			check:      "blocked_backends",
			wantStatus: HealthCrit,
			wantScore:  100 - critPenalty,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := healthyBase()
			tt.mutate(&s)
			rep := HealthScore(s)

			if got := checkByName(t, rep, tt.check); got.Status != tt.wantStatus {
				t.Errorf("%s status = %q, want %q", tt.check, got.Status, tt.wantStatus)
			}
			if rep.Score != tt.wantScore {
				t.Errorf("Score = %d, want %d", rep.Score, tt.wantScore)
			}
			if rep.Status != tt.wantStatus {
				t.Errorf("overall Status = %q, want %q", rep.Status, tt.wantStatus)
			}
		})
	}
}

func TestHealthScoreWorstStatusWins(t *testing.T) {
	s := healthyBase()
	s.BlockedBackends = 1        // warn
	s.BlksHit, s.BlksRead = 1, 9 // crit

	rep := HealthScore(s)
	if rep.Status != HealthCrit {
		t.Errorf("Status = %q, want %q (crit must outrank warn)", rep.Status, HealthCrit)
	}
	if want := 100 - critPenalty - warnPenalty; rep.Score != want {
		t.Errorf("Score = %d, want %d", rep.Score, want)
	}
}

func TestHealthScoreFloorsAtZero(t *testing.T) {
	s := HealthSnapshot{
		BlksHit: 0, BlksRead: 1000, // 0% cache hit  -> crit
		Backends: 100, MaxConnections: 100, // 100% utilization -> crit
		MaxFrozenXIDAge: 200_000_000, AutovacuumFreezeMaxAge: 200_000_000, // 100% -> crit
		BlockedBackends: 50, // crit
	}

	rep := HealthScore(s)
	if rep.Score != 0 {
		t.Errorf("Score = %d, want 0 (4 crits must floor, not go negative)", rep.Score)
	}
	if rep.Status != HealthCrit {
		t.Errorf("Status = %q, want %q", rep.Status, HealthCrit)
	}
}

func TestHealthScoreMissingDenominatorsAreOK(t *testing.T) {
	// A freshly started server: no I/O recorded and the settings unreadable.
	// Nothing is known, so nothing should be penalized.
	rep := HealthScore(HealthSnapshot{})

	if rep.Score != 100 {
		t.Errorf("Score = %d, want 100", rep.Score)
	}
	for _, c := range rep.Checks {
		if c.Status != HealthOK {
			t.Errorf("check %q = %q, want %q", c.Name, c.Status, HealthOK)
		}
	}
}
