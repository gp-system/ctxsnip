package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	_ "github.com/mattn/go-sqlite3"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var db *sql.DB
var root, dir string

func check(e error) {
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func must(q string, a ...any)       { _, e := db.Exec(q, a...); check(e) }
func command(a ...string) *exec.Cmd { c := exec.Command(a[0], a[1:]...); c.Dir = root; return c }
func capture(a ...string) string {
	c := command(a...)
	c.Stderr = os.Stderr
	b, e := c.Output()
	check(e)
	return string(b)
}
func hash(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func snapshot() map[string]string {
	m := map[string]string{}
	for _, p := range strings.Split(capture("git", "ls-files", "-co", "--exclude-standard", "-z", "--", "*.go"), "\x00") {
		if p == "" {
			continue
		}
		path := filepath.Join(root, p)
		info, e := os.Lstat(path)
		if e != nil || !info.Mode().IsRegular() {
			continue
		}
		b, e := os.ReadFile(path)
		check(e)
		m[p] = hash(b)
		fs := token.NewFileSet()
		f, e := parser.ParseFile(fs, p, b, 0)
		if e != nil {
			continue
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			var name strings.Builder
			if fn.Recv != nil {
				r := fn.Recv.List[0].Type
				name.Write(b[fs.PositionFor(r.Pos(), false).Offset:fs.PositionFor(r.End(), false).Offset])
				name.WriteString(".")
			}
			name.WriteString(fn.Name.Name)
			m[p+"#"+name.String()] = hash(b[fs.PositionFor(fn.Pos(), false).Offset:fs.PositionFor(fn.End(), false).Offset])
		}
	}
	return m
}
func syncMemory() map[string]string {
	m := snapshot()
	tx, e := db.Begin()
	check(e)
	_, e = tx.Exec("create temp table current(k text primary key,h text)")
	check(e)
	st, e := tx.Prepare("insert into current values(?,?)")
	check(e)
	for k, h := range m {
		_, e = st.Exec(k, h)
		check(e)
	}
	st.Close()
	_, e = tx.Exec(`insert into notes select k,current.h,case when old.h is null then 'added' else 'changed' end from current left join state old using(k) where old.h is not current.h and exists(select 1 from state);
 insert into notes select k,'','removed' from state where k not in(select k from current);
 delete from state; insert into state select * from current; drop table current`)
	check(e)
	check(tx.Commit())
	return m
}
func memory(q string) {
	rows, e := db.Query(`select n.k,n.msg,case when coalesce(s.h,'')=n.h then '' else '[stale]' end from notes n left join state s using(k) where instr(lower(n.k||' '||msg),lower(?))>0 order by n.rowid desc limit 10`, q)
	check(e)
	defer rows.Close()
	for rows.Next() {
		var k, msg, status string
		check(rows.Scan(&k, &msg, &status))
		fmt.Println(status, k, compact(msg, 240))
	}
	check(rows.Err())
}
func compact(s string, n int) string {
	lines := strings.Split(s, "\n")
	out := []string{}
	skip := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "ok \t") || strings.HasPrefix(l, "?   \t") || (len(out) > 0 && out[len(out)-1] == l) {
			skip++
			continue
		}
		out = append(out, l)
	}
	if skip > 0 {
		out = append(out, fmt.Sprintf("[%d successful/duplicate lines omitted]", skip))
	}
	r := []rune(strings.Join(out, "\n"))
	if len(r) <= n {
		if len(string(r)) >= len(s) {
			return s
		}
		return string(r)
	}
	return string(r[:n/2]) + "\n[... truncated ...]\n" + string(r[len(r)-n/2:])
}
func emit(b []byte, n int) {
	s := compact(string(b), n)
	if s != string(b) {
		f, e := os.CreateTemp(dir, "log-")
		check(e)
		_, e = f.Write(b)
		check(e)
		check(f.Close())
		check(os.Rename(f.Name(), filepath.Join(dir, "last.log")))
	}
	fmt.Println(s)
	must("insert into metrics values(?,?,?)", time.Now().Unix(), len(b), len(s))
}
func main() {
	a := os.Args[1:]
	if len(a) == 0 {
		check(fmt.Errorf("usage: ctxsnip init|context|memory|run|doctor|status|stats"))
	}
	root = strings.TrimSpace(capture("git", "rev-parse", "--show-toplevel"))
	if a[0] == "init" {
		fmt.Print(capture("codegraph", "init", "--local-only", "-y"))
	}
	if a[0] == "doctor" || a[0] == "status" {
		fmt.Print(capture("codegraph", "status"))
		return
	}
	dir = filepath.Join(root, ".codegraph", "ctxsnip")
	if _, e := os.Stat(filepath.Dir(dir)); e != nil {
		check(fmt.Errorf("run ctxsnip init first"))
	}
	for _, p := range []string{filepath.Dir(dir), dir, filepath.Join(dir, "local.db")} {
		if st, e := os.Lstat(p); e == nil && st.Mode()&os.ModeSymlink != 0 {
			check(fmt.Errorf("unsafe symlink %s", p))
		}
	}
	check(os.MkdirAll(dir, 0700))
	var e error
	db, e = sql.Open("sqlite3", filepath.Join(dir, "local.db")+"?_busy_timeout=5000&_txlock=immediate")
	check(e)
	defer db.Close()
	must(`create table if not exists state(k text primary key,h text);
 create table if not exists notes(k text,h text,msg text);
 create table if not exists metrics(t integer,raw integer,shown integer)`)
	switch a[0] {
	case "init":
		fmt.Println(len(syncMemory()), "tracked Go files and functions")
	case "stats":
		stats()
	case "run":
		if len(a) < 2 {
			check(fmt.Errorf("missing command"))
		}
		args := a[1:]
		if strings.Join(args, " ") == "git status" {
			args = append(args, "--short", "--branch")
		}
		c := exec.Command(args[0], args[1:]...)
		b, err := c.CombinedOutput()
		if c.ProcessState == nil {
			check(err)
		}
		if err != nil && len(b) > 3200 {
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, "FAIL") || strings.Contains(line, "error:") || strings.HasPrefix(line, "panic:") {
					fmt.Println(compact(line, 300))
					break
				}
			}
		}
		emit(b, 3200)
		if err != nil {
			os.Exit(c.ProcessState.ExitCode())
		}
	case "context":
		n := 800
		if len(a) > 1 {
			if v := map[string]int{"--debug": 2000, "--feature": 4000, "--architecture": 8000}[a[1]]; v > 0 {
				n = v
				a = a[1:]
			}
		}
		if len(a) < 2 {
			check(fmt.Errorf("missing task"))
		}
		q := strings.Join(a[1:], " ")
		syncMemory()
		capture("codegraph", "sync")
		b := capture("codegraph", "context", "-n", fmt.Sprint(n/400+2), "--", q)
		emit([]byte(b), 3*n)
		memory(q)
	case "memory":
		m := syncMemory()
		if len(a) >= 4 && a[1] == "add" {
			h, ok := m[a[2]]
			if !ok {
				check(fmt.Errorf("unknown Go file or file#function"))
			}
			must("insert into notes values(?,?,?)", a[2], h, strings.Join(a[3:], " "))
			return
		}
		if len(a) < 2 || a[1] != "search" {
			check(fmt.Errorf("memory search [query] | memory add file[#symbol] note"))
		}
		memory(strings.Join(a[2:], " "))
	default:
		check(fmt.Errorf("unknown command"))
	}
}
func stats() {
	var raw, shown int
	check(db.QueryRow("select coalesce(sum(raw),0),coalesce(sum(shown),0) from metrics").Scan(&raw, &shown))
	fmt.Printf("Filtered bytes %d -> %d\n", raw, shown)
	home, _ := os.UserHomeDir()
	var input, cached, output, count int64
	e := filepath.WalkDir(filepath.Join(home, ".codex/sessions"), func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		f, e := os.Open(p)
		if e != nil {
			return e
		}
		defer f.Close()
		dec := json.NewDecoder(f)
		var i, c, o int64
		matched := false
		for {
			var event struct {
				Payload struct {
					Type, Cwd string
					Info      struct {
						Total struct {
							Input  int64 `json:"input_tokens"`
							Cached int64 `json:"cached_input_tokens"`
							Output int64 `json:"output_tokens"`
						} `json:"total_token_usage"`
					}
				}
			}
			if dec.Decode(&event) != nil {
				break
			}
			v := event.Payload
			if v.Cwd != "" {
				matched = v.Cwd == root
				if !matched {
					return nil
				}
			}
			if v.Type == "token_count" {
				last := v.Info.Total
				if last.Input > 0 {
					i, c, o = last.Input, last.Cached, last.Output
				}
			}
		}
		if matched && i > 0 {
			input += i
			cached += c
			output += o
			count++
		}
		return nil
	})
	check(e)
	fmt.Println("Codex sessions / input / cached / output:", count, input, cached, output)
}
