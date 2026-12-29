// Command oncall prints shifts of the On-Call Mode for the tests, and the
// compatibility matrix for the documentation. The game does not contain it.
//
//	oncall -each          one easy shift for each fault
//	oncall -count 10      hard shifts, always the same ones
//	oncall -matrix it     the matrix, as Markdown
//
// Shifts are printed as JSON lines with id, faults and solution.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"kubesouls/internal/mission"
	"kubesouls/internal/oncall"
)

func main() {
	dir := flag.String("dir", "../charts/kubesouls/oncall", "directory of the faults")
	each := flag.Bool("each", false, "one easy shift for each fault")
	count := flag.Int("count", 0, "how many hard shifts")
	matrix := flag.String("matrix", "", "print the compatibility matrix, in it or en")
	flag.Parse()
	if err := run(*dir, *each, *count, *matrix); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string, each bool, count int, matrix string) error {
	l, err := oncall.Load(dir, mission.Vars{WorkloadImage: "w:1", WorkloadRepo: "w", WorkloadTag: "1"})
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	show := func(m *mission.Mission) error {
		var faults []string
		for _, x := range m.Shift.Lessons {
			faults = append(faults, x.Fault)
		}
		return out.Encode(map[string]any{"id": m.Metadata.ID, "faults": strings.Join(faults, "+"), "solution": m.Shift.Solution})
	}
	if each {
		seen := map[string]bool{}
		for seed := uint32(0); len(seen) < len(l.Faults) && seed < 100_000; seed++ {
			m, err := l.Generate(l.Code(1, seed))
			if err != nil {
				return err
			}
			if id := m.Shift.Lessons[0].Fault; !seen[id] {
				seen[id] = true
				if err := show(m); err != nil {
					return err
				}
			}
		}
		if len(seen) < len(l.Faults) {
			return fmt.Errorf("only %d faults of %d came up", len(seen), len(l.Faults))
		}
	}
	for i := range count {
		m, err := l.Generate(l.Code(3+i%3, uint32(1000+i)))
		if err != nil {
			return err
		}
		if err := show(m); err != nil {
			return err
		}
	}
	if matrix != "" {
		printMatrix(l, matrix)
	}
	return nil
}

func printMatrix(l *oncall.Library, lang string) {
	pick := func(t *mission.Text) string {
		if lang == "it" {
			return t.IT
		}
		return t.EN
	}
	for i, a := range l.Faults {
		for _, b := range l.Faults[i+1:] {
			if why := oncall.SameApp(a, b); why != nil {
				fmt.Printf("| %s | %s | %s |\n", a.ID, b.ID, pick(why))
			}
		}
	}
}
