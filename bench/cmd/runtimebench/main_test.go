package main

import (
	"reflect"
	"testing"
	"time"
)

func TestParsePositiveInts(t *testing.T) {
	got, err := parsePositiveInts("1, 16,64")
	if err != nil {
		t.Fatalf("parsePositiveInts() error = %v", err)
	}
	want := []int{1, 16, 64}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parsePositiveInts() = %v, want %v", got, want)
	}
}

func TestParsePositiveIntsRejectsInvalidValues(t *testing.T) {
	for _, input := range []string{"", "0", "-1", "x"} {
		if _, err := parsePositiveInts(input); err == nil {
			t.Fatalf("parsePositiveInts(%q) error = nil", input)
		}
	}
}

func TestPercentileMS(t *testing.T) {
	values := []time.Duration{
		1 * time.Millisecond,
		2 * time.Millisecond,
		3 * time.Millisecond,
		4 * time.Millisecond,
		5 * time.Millisecond,
	}
	if got := percentileMS(values, 0.50); got != 3 {
		t.Fatalf("p50 = %v, want 3", got)
	}
	if got := percentileMS(values, 1); got != 5 {
		t.Fatalf("max = %v, want 5", got)
	}
}
