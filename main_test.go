package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompact(t *testing.T) {
	raw := strings.Repeat("?   \tpkg\n", 100) + "FAIL test\n"
	s := compact(raw, 100)
	if !strings.Contains(s, "FAIL test") || len(s) > 100 {
		t.Fatal(s)
	}
	if !strings.HasSuffix(compact(strings.Repeat("x", 500)+"end", 100), "end") {
		t.Fatal("tail lost")
	}
}
func TestMemory(t *testing.T) {
	root = t.TempDir()
	capture("git", "init", "-q")
	dir = filepath.Join(root, ".codegraph", "ctxsnip")
	os.MkdirAll(dir, 0700)
	var e error
	db, e = sql.Open("sqlite3", filepath.Join(dir, "local.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	must("create table state(k text primary key,h text);create table notes(k text,h text,msg text)")
	for _, v := range []string{"1", "2", "2"} {
		if e := os.WriteFile(filepath.Join(root, "x.go"), []byte("package x;func A()int{return "+v+"}"), 0600); e != nil {
			t.Fatal(e)
		}
		syncMemory()
	}
	os.Remove(filepath.Join(root, "x.go"))
	syncMemory()
	var n int
	check(db.QueryRow("select count(*) from notes where k='x.go#A' and msg in ('removed','changed')").Scan(&n))
	if n != 2 {
		t.Fatal(n)
	}
}
