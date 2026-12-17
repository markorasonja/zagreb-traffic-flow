package city

import "testing"

func TestZagrebIsConsistent(t *testing.T) {
	c, err := Zagreb()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Times) != len(c.Edges) {
		t.Fatalf("%d travel times for %d roads", len(c.Times), len(c.Edges))
	}
	for i, e := range c.Edges {
		if e.Length <= 0 || e.Speed <= 0 || e.Lanes == 0 || len(e.Points) < 2 || c.Times[i] <= 0 {
			t.Fatalf("road %d is not valid: %+v", i, e)
		}
		for m := e.FirstMove; m < e.FirstMove+e.MoveCount; m++ {
			move := c.Moves[m]
			if move.From != int32(i) || c.Edges[move.To].From != e.To || move.Lanes == 0 || move.Lanes>>e.Lanes != 0 {
				t.Fatalf("move %d from road %d is not valid: %+v", m, i, move)
			}
		}
	}
	people := float32(0)
	for _, z := range c.Zones {
		people += z.People
	}
	if people < 760_000 || people > 775_000 {
		t.Errorf("the city has %.0f people, the census 767 131", people)
	}
	for _, b := range c.Bridges {
		if len(b.Edges) == 0 {
			t.Errorf("%s has no roads", b.Name)
		}
	}
}
