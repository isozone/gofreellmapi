package store

import (
	"testing"
)

func TestRateLimitTracker_RPM(t *testing.T) {
	t_ := NewRateLimitTracker()
	for i := 0; i < 10; i++ {
		t_.RecordRequest(1, 0)
	}
	if t_.OverRPM(1, 10) {
		t.Fatalf("10 reqs should not exceed limit 10")
	}
	t_.RecordRequest(1, 0)
	if !t_.OverRPM(1, 10) {
		t.Fatalf("11 reqs should exceed limit 10")
	}
	if t_.OverRPM(1, 0) {
		t.Fatalf("limit 0 must mean unlimited")
	}
}

func TestRateLimitTracker_TPM(t *testing.T) {
	t_ := NewRateLimitTracker()
	for i := 0; i < 5; i++ {
		t_.RecordRequest(1, 100)
	}
	if t_.OverTPM(1, 500) {
		t.Fatalf("500 tokens should not exceed limit 500")
	}
	t_.RecordRequest(1, 1)
	if !t_.OverTPM(1, 500) {
		t.Fatalf("501 tokens should exceed limit 500")
	}
}

func TestRateLimitTracker_RPD_TPD(t *testing.T) {
	t_ := NewRateLimitTracker()
	for i := 0; i < 100; i++ {
		t_.RecordRequest(1, 10)
	}
	if !t_.OverRPD(1, 99) {
		t.Fatalf("100 requests should exceed RPD limit 99")
	}
	if t_.OverTPD(1, 1000) {
		t.Fatalf("1000 tokens should not exceed TPD limit 1000")
	}
	t_.RecordRequest(1, 1)
	if !t_.OverTPD(1, 1000) {
		t.Fatalf("1001 tokens should exceed TPD limit 1000")
	}
}

func TestRateLimitTracker_Stats(t *testing.T) {
	t_ := NewRateLimitTracker()
	t_.RecordRequest(1, 100)
	t_.RecordRequest(1, 200)
	s := t_.Stats(1)
	if s.RPM != 2 {
		t.Fatalf("want RPM=2, got %d", s.RPM)
	}
	if s.RPD != 2 {
		t.Fatalf("want RPD=2, got %d", s.RPD)
	}
	if s.TPM != 300 {
		t.Fatalf("want TPM=300, got %d", s.TPM)
	}
	if s.TPD != 300 {
		t.Fatalf("want TPD=300, got %d", s.TPD)
	}
	z := t_.Stats(999)
	if z.RPM != 0 || z.RPD != 0 || z.TPM != 0 || z.TPD != 0 {
		t.Fatalf("unknown key should return zeroed stats, got %+v", z)
	}
}

func TestRateLimitTracker_MultipleKeys(t *testing.T) {
	t_ := NewRateLimitTracker()
	t_.RecordRequest(1, 100)
	t_.RecordRequest(2, 200)
	s1 := t_.Stats(1)
	s2 := t_.Stats(2)
	if s1.RPM != 1 || s2.RPM != 1 {
		t.Fatalf("each key should have its own counter, got s1=%d s2=%d", s1.RPM, s2.RPM)
	}
	if s1.TPM != 100 || s2.TPM != 200 {
		t.Fatalf("TPM should be per-key, got s1=%d s2=%d", s1.TPM, s2.TPM)
	}
}
