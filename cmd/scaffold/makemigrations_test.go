package main

import (
	"reflect"
	"testing"
)

func TestParseMakemigrationsArgs(t *testing.T) {
	tests := []struct {
		args    []string
		domain  string
		renames []string
		wantErr bool
	}{
		{nil, "", nil, false},
		{[]string{"catalog"}, "catalog", nil, false},
		{[]string{"catalog", "--rename=products.title:name", "--rename=products.a:b"}, "catalog", []string{"products.title:name", "products.a:b"}, false},
		{[]string{"a", "b"}, "", nil, true},
		{[]string{"--bogus"}, "", nil, true},
	}
	for _, tt := range tests {
		domain, renames, err := parseMakemigrationsArgs(tt.args)
		if (err != nil) != tt.wantErr || domain != tt.domain || !reflect.DeepEqual(renames, tt.renames) {
			t.Errorf("parseMakemigrationsArgs(%q) = %q, %q, %v", tt.args, domain, renames, err)
		}
	}
}
