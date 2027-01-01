package ai

import (
	"slices"
	"sort"
	"strings"

	"github.com/yjlion/genwell/internal/cards"
)

const (
	loreDepth  = 4 // messages, if the book does not say
	loreRounds = 5 // of entries that bring up other entries
	loreShare  = 5 // at most one part in this many of what the model can take in
)

// lore finds the entries of everybody's book, and the chat's, that the latest messages bring
// up. text is for the prompt, and used are their names.
func (t Talk) lore(context int) (text string, used []string) {
	type hit struct {
		cards.Entry
		book int
		who  string
	}
	var hits []hit
	people := append([]Actor{t.Speaker}, t.Others...)
	people = append(people, Actor{Name: t.Speaker.Name, Lore: t.Lore}) // the chat's own
	for n, p := range people {
		rest := p.Lore.Entries
		said := func(depth int) string {
			var b strings.Builder
			for _, l := range t.Lines[max(0, len(t.Lines)-depth):] {
				b.WriteString(l.Text + "\n")
			}
			return b.String()
		}
		depth, found := p.Lore.Depth, ""
		if depth == 0 {
			depth = loreDepth
		}
		for round := 0; round <= loreRounds; round++ {
			var left []cards.Entry
			next := ""
			for _, e := range rest {
				d := depth
				if e.Depth > 0 {
					d = e.Depth
				}
				hay := said(d)
				if round > 0 {
					hay = found
				}
				if (round == 0 && e.Always) || e.Matches(hay) {
					e.Text = strings.TrimSpace(Names(e.Text, p.Name, t.Me.Name))
					hits, next = append(hits, hit{e, n, p.Name}), next+e.Text+"\n"
				} else {
					left = append(left, e)
				}
			}
			if rest = left; !p.Lore.Recursive || next == "" {
				break
			}
			found = next
		}
	}
	// What always counts comes first, then what matters most.
	sort.SliceStable(hits, func(i, j int) bool {
		x, y := hits[i], hits[j]
		if x.Always != y.Always {
			return x.Always
		}
		if x.Priority != y.Priority {
			return x.Priority > y.Priority
		}
		return x.Order < y.Order
	})
	room, spent := context/loreShare, make([]int, len(people))
	seen := map[string]bool{}
	var kept []hit
	for _, h := range hits {
		n, budget := Tokens(h.Text), people[h.book].Lore.Budget
		if seen[h.Text] || n > room || (budget > 0 && spent[h.book]+n > budget) {
			continue // whole entries only: half a note can say the opposite
		}
		seen[h.Text] = true
		room, spent[h.book] = room-n, spent[h.book]+n
		kept = append(kept, h)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Order < kept[j].Order })
	var out []string
	for _, h := range kept {
		out = append(out, h.Text)
		if !slices.Contains(used, h.Name) {
			used = append(used, h.Name)
		}
	}
	return strings.Join(out, "\n\n"), used
}
