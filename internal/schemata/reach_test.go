package schemata_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ibrhmkoz/alel/internal/schemata"
)

func TestParseReachReadsOneMarkPerLine(t *testing.T) {
	t.Parallel()
	reach := schemata.ParseReach([]byte("3\n-3\n7\n3\n12\n"))
	if !reach.Reached(3) || !reach.Reached(7) || !reach.Reached(12) {
		t.Errorf("sites 3, 7 and 12 are not all reached: %v", reach)
	}
	if reach.Reached(4) {
		t.Errorf("a site nobody ran counts as reached: %v", reach)
	}
	if !reach.Infected(3) {
		t.Error("site 3 is not infected")
	}
	if reach.Infected(7) {
		t.Error("an uninfected site counts as infected")
	}
	if got, want := reach.Sites(), []int{3, 7, 12}; !reflect.DeepEqual(got, want) {
		t.Errorf("Sites() = %v, want %v", got, want)
	}
}

func TestParseReachSkipsWhatIsNotAMark(t *testing.T) {
	t.Parallel()
	reach := schemata.ParseReach([]byte("5\nx\n0\n\n 6 \n7x\n"))
	if got, want := reach.Sites(), []int{5, 6}; !reflect.DeepEqual(got, want) {
		t.Errorf("Sites() = %v, want %v", got, want)
	}
	if reach.Reached(0) || reach.Infected(0) {
		t.Error("a line that is not a number, or 0, is a mark")
	}
}

func TestParseReachOfNothingReachesNothing(t *testing.T) {
	t.Parallel()
	for _, data := range [][]byte{nil, {}, []byte("\n")} {
		reach := schemata.ParseReach(data)
		if len(reach.Sites()) != 0 || reach.Reached(1) || reach.Infected(1) {
			t.Errorf("ParseReach(%q) reaches something: %v", data, reach)
		}
	}
	var none schemata.Reach
	if none.Reached(1) || none.Infected(1) || len(none.Sites()) != 0 {
		t.Error("a nil Reach reaches something")
	}
}

func TestTallyCountsTestsPerSite(t *testing.T) {
	t.Parallel()
	reached, infected := schemata.Tally([]schemata.Reach{
		schemata.ParseReach([]byte("1\n1\n-1\n-1\n")),
		schemata.ParseReach([]byte("1\n-1\n2\n")),
		schemata.ParseReach([]byte("1\n")),
		schemata.ParseReach([]byte("1\n-1\n")),
		{},
	})
	if want := map[int]int{1: 4, 2: 1}; !reflect.DeepEqual(reached, want) {
		t.Errorf("reached = %v, want %v", reached, want)
	}
	if want := map[int]int{1: 3}; !reflect.DeepEqual(infected, want) {
		t.Errorf("infected = %v, want %v", infected, want)
	}
}

func TestSitesComeInOrder(t *testing.T) {
	t.Parallel()
	var file []byte
	var want []int
	for id := 40; id >= 1; id-- {
		file = append(file, fmt.Sprintln(id)...)
	}
	for id := 1; id <= 40; id++ {
		want = append(want, id)
	}
	if got := schemata.ParseReach(file).Sites(); !reflect.DeepEqual(got, want) {
		t.Errorf("Sites() = %v, want 1 to 40", got)
	}
}
