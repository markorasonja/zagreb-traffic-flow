package prepare

import (
	"container/heap"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
)

const (
	laneWidth = 3.2
	// Junctions closer than these distances are treated as one.
	mergeLength       = 20.0
	mergeSignalLength = 45.0
	maxJunctionSize   = 90.0

	signalRange = 50.0
	signRange   = 35.0
	trimLength  = 8.0

	leftTurn  = 0.6
	rightTurn = -0.6
)

// segment is a one-way road between two nodes that matter.
type segment struct {
	nodes             []int64
	firstWay, lastWay int64
	ways              []int64
	tags              map[string]string
	direction         string
	class             city.Class
	link, roundabout  bool
	twoWay            bool
	lanes             int
	lanesKnown        bool
	speed             float64
	length            float64
	turnLanes         []string
	internal, removed bool
}

func (s *segment) first() int64 { return s.nodes[0] }
func (s *segment) last() int64  { return s.nodes[len(s.nodes)-1] }

type roadBuilder struct {
	nodes    map[int64]element
	rules    map[turnKey][]turnRule
	segments []*segment
	// cut holds nodes where roads leave the modelled area.
	cut map[int64]bool

	parent   map[int64]int64
	signals  map[int64]bool
	ids      map[*segment]int32
	junction map[int64]int32
	external []*segment

	// overWater holds ways tagged as bridges.
	overWater map[int64]bool

	city *city.City
	// refs are the road numbers of edges, such as A1 or D30.
	refs     []string
	edgeWays [][]int64
	cutIn    []int32
	cutOut   []int32
}

func buildRoads(dir string, c *city.City) (*roadBuilder, error) {
	elements, err := readElements(filepath.Join(dir, "roads.json"))
	if err != nil {
		return nil, err
	}
	rules, err := readTurnRules(filepath.Join(dir, "turns.json"))
	if err != nil {
		return nil, err
	}
	b := &roadBuilder{
		nodes:     make(map[int64]element),
		rules:     rules,
		cut:       make(map[int64]bool),
		parent:    make(map[int64]int64),
		signals:   make(map[int64]bool),
		overWater: make(map[int64]bool),
		city:      c,
	}
	var ways []element
	for _, e := range elements {
		if e.Type == "node" {
			b.nodes[e.ID] = e
		} else if e.Type == "way" && openToCars(e.Tags) {
			ways = append(ways, e)
			if e.Tags["bridge"] != "" && e.Tags["bridge"] != "no" {
				b.overWater[e.ID] = true
			}
		}
	}
	b.split(ways)
	b.guessLanes()
	b.joinStraight()
	b.mergeJunctions()
	b.buildEdges()
	b.keepConnected()
	b.setPhases()
	b.setYields()
	b.setLanes()
	return b, nil
}

func (b *roadBuilder) point(id int64) city.Point {
	n := b.nodes[id]
	return project(n.Lat, n.Lon)
}

func (b *roadBuilder) line(ids []int64) []city.Point {
	points := make([]city.Point, len(ids))
	for i, id := range ids {
		points[i] = b.point(id)
	}
	return points
}

// split cuts ways at shared nodes and at the border of the area.
func (b *roadBuilder) split(ways []element) {
	uses := make(map[int64]int)
	for _, w := range ways {
		for _, id := range w.Nodes {
			uses[id]++
		}
		uses[w.Nodes[0]]++
		uses[w.Nodes[len(w.Nodes)-1]]++
	}
	for _, w := range ways {
		var part []int64
		flush := func() {
			if len(part) > 1 {
				b.addSegments(w, slices.Clone(part))
			}
		}
		for i, id := range w.Nodes {
			n := b.nodes[id]
			if !inside(n.Lat, n.Lon) {
				if len(part) > 0 {
					b.cut[part[len(part)-1]] = true
					flush()
				}
				part = nil
				continue
			}
			if len(part) == 0 && i > 0 {
				b.cut[id] = true
			}
			part = append(part, id)
			if uses[id] > 1 && len(part) > 1 {
				flush()
				part = []int64{id}
			}
		}
		flush()
	}
}

func (b *roadBuilder) addSegments(w element, nodes []int64) {
	total := length(b.line(nodes))
	if total == 0 {
		return
	}
	forward, backward := directions(w.Tags)
	add := func(nodes []int64, direction string) {
		b.segments = append(b.segments, &segment{
			nodes: nodes, firstWay: w.ID, lastWay: w.ID, ways: []int64{w.ID},
			tags: w.Tags, direction: direction,
			class: roadClass(w.Tags), link: isLink(w.Tags), roundabout: isRoundabout(w.Tags),
			twoWay: forward && backward,
			lanes:  laneCount(w.Tags, direction), lanesKnown: w.Tags["lanes"] != "" || w.Tags["lanes:"+direction] != "",
			speed: speedLimit(w.Tags), length: total,
			turnLanes: turnLanes(w.Tags, direction),
		})
	}
	if forward {
		add(nodes, "forward")
	}
	if backward {
		reversed := slices.Clone(nodes)
		slices.Reverse(reversed)
		add(reversed, "backward")
	}
}

// guessLanes fills in missing lane counts of one-way roads from the roads before and after them.
func (b *roadBuilder) guessLanes() {
	in, out := make(map[int64][]*segment), make(map[int64][]*segment)
	for _, s := range b.segments {
		out[s.first()] = append(out[s.first()], s)
		in[s.last()] = append(in[s.last()], s)
	}
	most := func(s *segment, others []*segment) int {
		lanes := 0
		for _, o := range others {
			if o != s && o.lanesKnown && !o.twoWay && o.class == s.class && o.link == s.link {
				lanes = max(lanes, o.lanes)
			}
		}
		return lanes
	}
	for changed := true; changed; {
		changed = false
		for _, s := range b.segments {
			if s.lanesKnown || s.twoWay || s.class < city.Tertiary {
				continue
			}
			before, after := most(s, in[s.first()]), most(s, out[s.last()])
			if before == 0 && after == 0 {
				continue
			}
			s.lanes, s.lanesKnown, changed = max(before, after), true, true
			if before > 0 && after > 0 {
				s.lanes = min(before, after)
			}
		}
	}
}

// joinStraight removes nodes where a road only continues.
func (b *roadBuilder) joinStraight() {
	in, out := make(map[int64][]*segment), make(map[int64][]*segment)
	for _, s := range b.segments {
		out[s.first()] = append(out[s.first()], s)
		in[s.last()] = append(in[s.last()], s)
	}
	ids := make([]int64, 0, len(in))
	for id := range in {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	similar := func(a, c *segment) bool {
		return a.lanes == c.lanes && a.roundabout == c.roundabout && a.twoWay == c.twoWay &&
			math.Abs(a.speed-c.speed) < 3 && a.class == c.class && a.link == c.link && a.first() != c.last()
	}
	for _, id := range ids {
		if b.cut[id] {
			continue
		}
		type pair struct{ a, c *segment }
		var pairs []pair
		arriving, leaving := in[id], out[id]
		switch {
		case len(arriving) == 1 && len(leaving) == 1:
			pairs = []pair{{arriving[0], leaving[0]}}
		case len(arriving) == 2 && len(leaving) == 2:
			for _, a := range arriving {
				for _, c := range leaving {
					if c.last() != a.first() {
						pairs = append(pairs, pair{a, c})
					}
				}
			}
			if len(pairs) != 2 || pairs[0].a == pairs[1].a || pairs[0].c == pairs[1].c {
				continue
			}
		default:
			continue
		}
		joined := true
		for _, p := range pairs {
			joined = joined && similar(p.a, p.c)
		}
		if !joined {
			continue
		}
		for _, p := range pairs {
			a, c := p.a, p.c
			s := *a
			s.nodes = append(slices.Clone(a.nodes), c.nodes[1:]...)
			s.lastWay = c.lastWay
			s.ways = append(slices.Clone(a.ways), c.ways...)
			s.length = a.length + c.length
			s.speed = s.length / (a.length/a.speed + c.length/c.speed)
			s.turnLanes = c.turnLanes
			if c.length > a.length {
				s.tags, s.direction = c.tags, c.direction
			}
			a.removed, c.removed = true, true
			b.segments = append(b.segments, &s)
			replace(out[s.first()], a, &s)
			replace(in[s.last()], c, &s)
		}
		in[id], out[id] = nil, nil
	}
	b.segments = slices.DeleteFunc(b.segments, func(s *segment) bool { return s.removed })
}

func replace(list []*segment, old, new *segment) {
	for i := range list {
		if list[i] == old {
			list[i] = new
		}
	}
}

func (b *roadBuilder) find(id int64) int64 {
	for {
		parent, exists := b.parent[id]
		if !exists || parent == id {
			return id
		}
		id = parent
	}
}

// mergeJunctions groups nodes that form one junction, such as crossings of divided roads.
func (b *roadBuilder) mergeJunctions() {
	members := make(map[int64][]int64)
	for _, s := range b.segments {
		for _, id := range []int64{s.first(), s.last()} {
			members[id] = []int64{id}
		}
	}
	union := func(a, c int64) {
		a, c = b.find(a), b.find(c)
		if a == c || b.cut[a] || b.cut[c] {
			return
		}
		for _, p := range members[a] {
			for _, q := range members[c] {
				if dist(b.point(p), b.point(q)) > maxJunctionSize {
					return
				}
			}
		}
		b.parent[c] = a
		members[a] = append(members[a], members[c]...)
		if b.signals[c] {
			b.signals[a] = true
		}
		delete(members, c)
	}

	bySize := slices.Clone(b.segments)
	sort.SliceStable(bySize, func(i, j int) bool { return bySize[i].length < bySize[j].length })
	for _, s := range bySize {
		if s.length < mergeLength && !s.roundabout && s.class != city.Motorway {
			union(s.first(), s.last())
		}
	}
	for _, s := range b.segments {
		line := b.line(s.nodes)
		for i := len(s.nodes) - 1; i >= 1; i-- {
			if length(line[i:]) > signalRange {
				break
			}
			if isSignal(b.nodes[s.nodes[i]].Tags, s.direction) {
				b.signals[b.find(s.last())] = true
			}
		}
	}
	for _, s := range bySize {
		if s.length < mergeSignalLength && !s.roundabout &&
			b.signals[b.find(s.first())] && b.signals[b.find(s.last())] {
			union(s.first(), s.last())
		}
	}
	for _, s := range b.segments {
		s.internal = b.find(s.first()) == b.find(s.last()) && s.length < maxJunctionSize && len(members[b.find(s.first())]) > 1
	}
}

func (b *roadBuilder) allowed(way, node, to int64) bool {
	rules := b.rules[turnKey{way, node}]
	only, match := false, false
	for _, r := range rules {
		if !r.only && r.to == to {
			return false
		}
		only = only || r.only
		match = match || r.only && r.to == to
	}
	return !only || match
}

type step struct {
	segment  *segment
	previous *step
	cost     float64
}

type steps []*step

func (q steps) Len() int           { return len(q) }
func (q steps) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q steps) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *steps) Push(x any)        { *q = append(*q, x.(*step)) }
func (q *steps) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]
	return last
}

// buildEdges creates edges between junctions and the moves that join them.
func (b *roadBuilder) buildEdges() {
	outgoing := make(map[int64][]*segment)
	incomingCount, outgoingCount := make(map[int64]int), make(map[int64]int)
	for _, s := range b.segments {
		outgoing[s.first()] = append(outgoing[s.first()], s)
		if !s.internal {
			outgoingCount[b.find(s.first())]++
			incomingCount[b.find(s.last())]++
		}
	}

	b.ids = make(map[*segment]int32)
	b.junction = make(map[int64]int32)
	var external []*segment
	junctionOf := func(node int64) int32 {
		root := b.find(node)
		id, exists := b.junction[root]
		if !exists {
			id = int32(len(b.city.Junctions))
			b.junction[root] = id
			b.city.Junctions = append(b.city.Junctions, city.Junction{Center: b.point(root), Signal: b.signals[root]})
		}
		return id
	}
	lines := make(map[*segment][]city.Point)
	for _, s := range b.segments {
		if s.internal {
			continue
		}
		b.ids[s] = int32(len(external))
		external = append(external, s)

		// Edges end at the stop line, which leaves room for turns.
		line := b.line(s.nodes)
		from, to := 0.0, s.length
		trim := math.Min(trimLength, s.length*0.3)
		if incomingCount[b.find(s.first())]+outgoingCount[b.find(s.first())] > 2+2*boolInt(s.twoWay) {
			from = trim
		}
		if incomingCount[b.find(s.last())]+outgoingCount[b.find(s.last())] > 2+2*boolInt(s.twoWay) {
			to = s.length - trim
		}
		line = cut(line, from, to)
		lines[s] = line

		edge := city.Edge{
			Name: s.tags["name"], Class: s.class, Length: float32(length(line)), Speed: float32(s.speed),
			Lanes: uint8(s.lanes), Points: line, Bridge: -1, Reverse: -1,
			From: junctionOf(s.first()), To: junctionOf(s.last()),
		}
		if edge.Name == "" {
			edge.Name = s.tags["ref"]
		}
		if s.twoWay {
			edge.Offset = laneWidth / 2
		} else {
			edge.Offset = -laneWidth * float32(s.lanes-1) / 2
		}
		at := 0.0
		for i := 1; i < len(s.nodes)-1; i++ {
			at += dist(b.point(s.nodes[i-1]), b.point(s.nodes[i]))
			position := at - from
			if isCrossing(b.nodes[s.nodes[i]].Tags) && position > 5 && position < float64(edge.Length)-3 {
				edge.Crossings = append(edge.Crossings, city.Crossing{Position: float32(position), Activity: 1})
			}
		}
		b.city.Edges = append(b.city.Edges, edge)
		b.refs = append(b.refs, s.tags["ref"])
		b.edgeWays = append(b.edgeWays, s.ways)
	}
	b.pairDirections(external)

	for i, s := range external {
		edge := &b.city.Edges[i]
		edge.FirstMove = int32(len(b.city.Moves))
		for _, m := range b.movesFrom(s, outgoing, lines) {
			m.From = int32(i)
			b.city.Moves = append(b.city.Moves, m)
		}
		edge.MoveCount = int32(len(b.city.Moves)) - edge.FirstMove
		if b.cut[s.last()] {
			b.cutOut = append(b.cutOut, int32(i))
		}
		if b.cut[s.first()] {
			b.cutIn = append(b.cutIn, int32(i))
		}
	}
	b.external = external
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (b *roadBuilder) pairDirections(external []*segment) {
	type key struct{ first, second, last int64 }
	seen := make(map[key]int32)
	for i, s := range external {
		seen[key{s.first(), s.nodes[1], s.last()}] = int32(i)
	}
	for i, s := range external {
		if other, exists := seen[key{s.last(), s.nodes[len(s.nodes)-2], s.first()}]; exists && s.twoWay && other != int32(i) {
			b.city.Edges[i].Reverse = other
		}
	}
}

// movesFrom finds the ways to continue after a segment, across the whole junction.
func (b *roadBuilder) movesFrom(s *segment, outgoing map[int64][]*segment, lines map[*segment][]city.Point) []city.Move {
	var moves, backwards []city.Move
	reached := make(map[*segment]bool)
	open := steps{{segment: s}}
	inLine := lines[s]
	inHeading := heading(inLine[len(inLine)-2], inLine[len(inLine)-1])

	for len(open) > 0 {
		current := heap.Pop(&open).(*step)
		node := current.segment.last()
		for _, next := range outgoing[node] {
			if reached[next] || !b.allowed(current.segment.lastWay, node, next.firstWay) {
				continue
			}
			back := next.last() == current.segment.first() && next.twoWay && next.nodes[1] == current.segment.nodes[len(current.segment.nodes)-2]
			if next.internal {
				if !back {
					reached[next] = true
					heap.Push(&open, &step{segment: next, previous: current, cost: current.cost + next.length})
				}
				continue
			}
			reached[next] = true
			outLine := lines[next]
			angle := turnAngle(inHeading, heading(outLine[0], outLine[1]))
			m := city.Move{To: b.ids[next], Angle: float32(angle)}

			var inner []int64
			for at := current; at.previous != nil; at = at.previous {
				inner = append(at.segment.nodes[:len(at.segment.nodes)-1:len(at.segment.nodes)-1], inner...)
			}
			points := []city.Point{inLine[len(inLine)-1]}
			if length(b.line(append(inner, node))) > 0 || dist(points[0], outLine[0]) > 0.5 {
				points = append(points, b.line(append(inner, node))...)
			}
			points = append(points, outLine[0])
			m.Points = smooth(points, 2)
			m.Length = float32(length(m.Points))
			m.Speed = float32(moveSpeed(float64(m.Length), angle, math.Min(s.speed, next.speed)))
			if back || math.Abs(angle) > 2.75 {
				backwards = append(backwards, m)
			} else {
				moves = append(moves, m)
			}
		}
	}
	if len(moves) == 0 && len(backwards) > 0 {
		moves = backwards[:1]
	}
	sort.SliceStable(moves, func(i, j int) bool { return moves[i].Angle > moves[j].Angle })
	return moves
}

// moveSpeed limits sideways acceleration in turns.
func moveSpeed(length, angle, limit float64) float64 {
	const sideways, slowest = 2.5, 4.5
	angle = math.Abs(angle)
	if angle < 0.25 {
		return limit
	}
	if angle < 0.7 {
		// Exits and forks are smoother than the mapped lines.
		length = math.Max(length, 45)
	}
	return math.Min(limit, math.Max(slowest, math.Sqrt(sideways*math.Max(length, 8)/angle)))
}

// keepConnected removes roads that cannot be reached from everywhere.
func (b *roadBuilder) keepConnected() {
	edges, moves := b.city.Edges, b.city.Moves
	next := make([][]int32, len(edges)+1)
	border := int32(len(edges))
	for _, m := range moves {
		next[m.From] = append(next[m.From], m.To)
	}
	for _, e := range b.cutOut {
		if edges[e].Class >= city.Tertiary {
			next[e] = append(next[e], border)
		}
	}
	for _, e := range b.cutIn {
		if edges[e].Class >= city.Tertiary {
			next[border] = append(next[border], e)
		}
	}
	component := largestComponent(next)

	ids := make([]int32, len(edges))
	for i := range ids {
		ids[i] = -1
	}
	b.city.Edges, b.city.Moves = nil, nil
	var refs []string
	var ways [][]int64
	var external []*segment
	for _, old := range component {
		if old == border {
			continue
		}
		ids[old] = int32(len(b.city.Edges))
		b.city.Edges = append(b.city.Edges, edges[old])
		refs = append(refs, b.refs[old])
		ways = append(ways, b.edgeWays[old])
		external = append(external, b.external[old])
	}
	b.refs, b.edgeWays, b.external = refs, ways, external
	for i := range b.city.Edges {
		e := &b.city.Edges[i]
		if e.Reverse >= 0 {
			e.Reverse = ids[e.Reverse]
		}
		first := int32(len(b.city.Moves))
		for _, m := range moves[e.FirstMove : e.FirstMove+e.MoveCount] {
			if ids[m.To] >= 0 {
				m.From, m.To = int32(i), ids[m.To]
				b.city.Moves = append(b.city.Moves, m)
			}
		}
		e.FirstMove, e.MoveCount = first, int32(len(b.city.Moves))-first
	}
	renumber := func(list []int32) []int32 {
		var result []int32
		for _, e := range list {
			if ids[e] >= 0 {
				result = append(result, ids[e])
			}
		}
		return result
	}
	b.cutIn, b.cutOut = renumber(b.cutIn), renumber(b.cutOut)
}

// largestComponent finds the largest strongly connected component using Tarjan's algorithm.
func largestComponent(next [][]int32) []int32 {
	n := len(next)
	index, low := make([]int32, n), make([]int32, n)
	done := make([]bool, n)
	position := make([]int, n)
	var stack, calls, largest []int32
	count := int32(0)
	for root := range next {
		if index[root] != 0 {
			continue
		}
		calls = append(calls, int32(root))
		for len(calls) > 0 {
			node := calls[len(calls)-1]
			if index[node] == 0 {
				count++
				index[node], low[node] = count, count
				stack = append(stack, node)
			}
			if position[node] < len(next[node]) {
				other := next[node][position[node]]
				position[node]++
				if index[other] == 0 {
					calls = append(calls, other)
				} else if !done[other] {
					low[node] = min(low[node], index[other])
				}
				continue
			}
			calls = calls[:len(calls)-1]
			if len(calls) > 0 {
				parent := calls[len(calls)-1]
				low[parent] = min(low[parent], low[node])
			}
			if low[node] == index[node] {
				start := slices.Index(stack, node)
				for _, member := range stack[start:] {
					done[member] = true
				}
				if len(stack)-start > len(largest) {
					largest = slices.Clone(stack[start:])
				}
				stack = stack[:start]
			}
		}
	}
	slices.Sort(largest)
	return largest
}

func (b *roadBuilder) incoming() [][]int32 {
	incoming := make([][]int32, len(b.city.Junctions))
	for i, e := range b.city.Edges {
		incoming[e.To] = append(incoming[e.To], int32(i))
	}
	return incoming
}

func endHeading(e *city.Edge) float64 {
	last := len(e.Points) - 1
	return heading(e.Points[last-1], e.Points[last])
}

// setPhases splits the roads at every junction with lights into two directions.
func (b *roadBuilder) setPhases() {
	for j, incoming := range b.incoming() {
		junction := &b.city.Junctions[j]
		if !junction.Signal {
			continue
		}
		main, both := int32(-1), false
		weight := func(e int32) int { return int(b.city.Edges[e].Class)*10 + int(b.city.Edges[e].Lanes) }
		for _, e := range incoming {
			if main < 0 || weight(e) > weight(main) {
				main = e
			}
		}
		for _, e := range incoming {
			angle := math.Abs(turnAngle(endHeading(&b.city.Edges[main]), endHeading(&b.city.Edges[e])))
			if angle > math.Pi/4 && angle < 3*math.Pi/4 {
				b.city.Edges[e].Phase = 1
				both = true
			}
		}
		junction.Signal = both
	}
}

// rank orders roads at junctions without traffic lights. Higher goes first.
func (b *roadBuilder) rank(edge int32) int {
	s := b.external[edge]
	if s.roundabout {
		return 100
	}
	line := b.line(s.nodes)
	for i := len(s.nodes) - 1; i >= 1 && length(line[i:]) <= signRange; i-- {
		if isYieldSign(b.nodes[s.nodes[i]].Tags, s.direction) {
			return 0
		}
	}
	return int(s.class)*2 + 2 - boolInt(s.link)
}

// setYields finds crossing and merging moves and decides which go first.
func (b *roadBuilder) setYields() {
	moves := b.city.Moves
	for j, incoming := range b.incoming() {
		signal := b.city.Junctions[j].Signal
		var here []int32
		ranks := make(map[int32]int)
		for _, e := range incoming {
			edge := b.city.Edges[e]
			ranks[e] = b.rank(e)
			for m := edge.FirstMove; m < edge.FirstMove+edge.MoveCount; m++ {
				here = append(here, m)
			}
		}
		for _, a := range here {
			for _, c := range here {
				ma, mc := &moves[a], &moves[c]
				if ma.From == mc.From || ma.To != mc.To && !linesCross(ma.Points, mc.Points) {
					continue
				}
				if b.yieldsTo(ma, mc, signal, ranks) {
					ma.Yields = append(ma.Yields, c)
				}
			}
		}
	}
}

func (b *roadBuilder) yieldsTo(a, c *city.Move, signal bool, ranks map[int32]int) bool {
	ea, ec := &b.city.Edges[a.From], &b.city.Edges[c.From]
	leftA, leftC := a.Angle > leftTurn, c.Angle > leftTurn
	if signal {
		if ea.Phase != ec.Phase {
			return false
		}
		if leftA != leftC {
			return leftA
		}
		return a.To == c.To && math.Abs(float64(a.Angle)) > math.Abs(float64(c.Angle))
	}
	if ranks[a.From] != ranks[c.From] {
		return ranks[a.From] < ranks[c.From]
	}
	switch angle := turnAngle(endHeading(ea), endHeading(ec)); {
	case math.Abs(angle) > 2.4:
		if leftA != leftC {
			return leftA
		}
		return a.From > c.From
	case math.Abs(angle) < 0.5:
		return a.From > c.From
	default:
		// Vehicles from the right go first.
		return angle > 0
	}
}

// setLanes decides which lanes lead to which moves.
func (b *roadBuilder) setLanes() {
	for i := range b.city.Edges {
		e := &b.city.Edges[i]
		moves := b.city.Moves[e.FirstMove : e.FirstMove+e.MoveCount]
		lanes := int(e.Lanes)
		all := uint8(1<<lanes - 1)
		if len(moves) <= 1 || lanes == 1 {
			for j := range moves {
				moves[j].Lanes = all
			}
			continue
		}
		if marked := b.external[i].turnLanes; len(marked) == lanes {
			for j := range moves {
				for lane, value := range marked {
					if laneAllows(value, float64(moves[j].Angle)) {
						moves[j].Lanes |= 1 << lane
					}
				}
			}
			b.setForkLanes(moves, lanes)
		} else {
			hasLeft := moves[0].Angle > leftTurn
			for j := range moves {
				switch {
				case moves[j].Angle > leftTurn:
					moves[j].Lanes = 1
				case moves[j].Angle < rightTurn:
					moves[j].Lanes = 1 << (lanes - 1)
				default:
					moves[j].Lanes = all
					if hasLeft && lanes > 2 {
						moves[j].Lanes &^= 1
					}
				}
			}
			b.setForkLanes(moves, lanes)
		}
		used := uint8(0)
		for j := range moves {
			if moves[j].Lanes == 0 {
				moves[j].Lanes = uint8(1) << (j * lanes / len(moves))
			}
			used |= moves[j].Lanes
		}
		for lane := range lanes {
			if used&(1<<lane) == 0 {
				moves[lane*len(moves)/lanes].Lanes |= 1 << lane
			}
		}
	}
}

// setForkLanes sends exits to the outer lanes where a road splits without a sharp turn.
func (b *roadBuilder) setForkLanes(moves []city.Move, lanes int) {
	var ahead []int
	main := -1
	weight := func(m city.Move) float64 {
		to := b.city.Edges[m.To]
		return float64(to.Class)*10 + float64(to.Lanes) - math.Abs(float64(m.Angle))
	}
	for j := range moves {
		if math.Abs(float64(moves[j].Angle)) <= leftTurn {
			ahead = append(ahead, j)
			if main < 0 || weight(moves[j]) > weight(moves[main]) {
				main = j
			}
		}
	}
	if len(ahead) != 2 {
		return
	}
	side := ahead[0]
	if side == main {
		side = ahead[1]
	}
	count := min(int(b.city.Edges[moves[side].To].Lanes), lanes-1)
	mask := uint8(1<<count - 1)
	if side > main {
		mask <<= lanes - count
	}
	moves[side].Lanes = mask
	if lanes-count >= int(b.city.Edges[moves[main].To].Lanes) {
		moves[main].Lanes &^= mask
	}
}

func laneAllows(marking string, angle float64) bool {
	if marking == "" || marking == "none" {
		return math.Abs(angle) < 0.8
	}
	for _, value := range strings.Split(marking, ";") {
		switch {
		case value == "through" || strings.HasPrefix(value, "merge"):
			if math.Abs(angle) <= 0.6 {
				return true
			}
		case strings.HasSuffix(value, "left"):
			if angle > 0.3 {
				return true
			}
		case strings.HasSuffix(value, "right"):
			if angle < -0.3 {
				return true
			}
		}
	}
	return false
}

func (b *roadBuilder) summary() string {
	signals, total := 0, 0.0
	for _, j := range b.city.Junctions {
		signals += boolInt(j.Signal)
	}
	crossings, short := 0, 0
	for _, e := range b.city.Edges {
		total += float64(e.Length)
		crossings += len(e.Crossings)
		short += boolInt(e.Length < 12)
	}
	return fmt.Sprintf("%d edges (%.0f km, %d shorter than 12 m), %d moves, %d junctions with lights, %d crossings",
		len(b.city.Edges), total/1000, short, len(b.city.Moves), signals, crossings)
}
