package main

import (
	"flag"
	"io"
	"testing"
)

func TestParseFlexibleInterspersed(t *testing.T) {
	fs := flag.NewFlagSet("dns", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	typ := fs.String("type", "A", "")
	asJSON := fs.Bool("json", false, "")
	if err := parseFlexible(fs, []string{"example.com", "--type", "MX", "--json"}, "type"); err != nil {
		t.Fatalf("parseFlexible: %v", err)
	}
	if fs.NArg() != 1 || fs.Arg(0) != "example.com" {
		t.Fatalf("args = %v", fs.Args())
	}
	if *typ != "MX" || !*asJSON {
		t.Fatalf("type=%q json=%v", *typ, *asJSON)
	}
}

func TestParseFlexibleEqualsForm(t *testing.T) {
	fs := flag.NewFlagSet("tcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	timeout := fs.Int("timeout", 3, "")
	if err := parseFlexible(fs, []string{"example.com", "443", "--timeout=5"}, "timeout"); err != nil {
		t.Fatalf("parseFlexible: %v", err)
	}
	if *timeout != 5 || fs.NArg() != 2 || fs.Arg(0) != "example.com" || fs.Arg(1) != "443" {
		t.Fatalf("timeout=%d args=%v", *timeout, fs.Args())
	}
}

func TestParseFlexibleMissingValue(t *testing.T) {
	fs := flag.NewFlagSet("dns", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.String("type", "A", "")
	if err := parseFlexible(fs, []string{"example.com", "--type"}, "type"); err == nil {
		t.Fatal("expected error for missing flag value")
	}
}
