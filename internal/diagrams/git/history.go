package git

import (
	"fmt"
	"math"
	"slices"

	"github.com/imuxin/pele-go/internal/syntax"
)

type commitKind string

const (
	normal     commitKind = "normal"
	reverse    commitKind = "reverse"
	highlight  commitKind = "highlight"
	merged     commitKind = "merge"
	cherryPick commitKind = "cherry-pick"
	noCommit              = -1
)

type commit struct {
	id, message string
	branch      int
	parents     []int
	picked      int
	kind, shape commitKind
	tags        []string
	customID    bool
}

type branch struct {
	name  string
	order float64
	head  int
}

type presentation struct {
	title, accTitle, description string
	direction                    string
	showBranches, showLabels     bool
	parallel                     bool
}

type history struct {
	presentation
	branches []branch
	commits  []commit
}

type builder struct {
	branches                 []branch
	commits                  []commit
	branchByName, commitByID map[string]int
	current, edges, maxEdges int
}

func newBuilder(config map[string]any, limit int) builder {
	main, _ := config["mainBranchName"].(string)
	if main == "" {
		main = "main"
	}
	var order float64
	switch value := config["mainBranchOrder"].(type) {
	case int:
		order = float64(value)
	case float64:
		if !math.IsNaN(value) && !math.IsInf(value, 0) {
			order = value
		}
	}
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	return builder{
		branches:     []branch{{name: main, order: order, head: noCommit}},
		branchByName: map[string]int{main: 0}, commitByID: make(map[string]int), maxEdges: limit,
	}
}

func (b builder) complete(view presentation) history {
	return history{presentation: view, branches: b.branches, commits: b.commits}
}

func semantic(message string) *syntax.Error {
	return &syntax.Error{Code: syntax.CodeSemantic, Message: message}
}

func (b *builder) createBranch(name string, order float64) *syntax.Error {
	if _, exists := b.branchByName[name]; exists {
		return semantic(fmt.Sprintf("Branch %q already exists.", name))
	}
	b.branchByName[name] = len(b.branches)
	b.branches = append(b.branches, branch{name, order, b.branches[b.current].head})
	b.current = len(b.branches) - 1
	return nil
}

func (b *builder) checkout(name string) *syntax.Error {
	branch, exists := b.branchByName[name]
	if !exists {
		return semantic(fmt.Sprintf("Branch %q does not exist.", name))
	}
	b.current = branch
	return nil
}

func (b *builder) commit(p properties) *syntax.Error {
	var parents []int
	if head := b.branches[b.current].head; head != noCommit {
		parents = []int{head}
	}
	shape := p.shape
	if shape == "" {
		shape = normal
	}
	return b.append(commit{
		id: p.id, message: p.message, parents: parents, kind: shape, shape: shape, tags: p.tags,
	})
}

func (b *builder) merge(name string, p properties) *syntax.Error {
	other, exists := b.branchByName[name]
	if !exists {
		return semantic(fmt.Sprintf("Branch %q does not exist.", name))
	}
	if other == b.current {
		return semantic("Cannot merge a branch into itself.")
	}
	currentHead, otherHead := b.branches[b.current].head, b.branches[other].head
	if currentHead == noCommit || otherHead == noCommit {
		return semantic("Both branches need a commit before merging.")
	}
	if currentHead == otherHead {
		return semantic("Cannot merge branches with the same head.")
	}
	if _, exists := b.commitByID[p.id]; exists {
		return semantic(fmt.Sprintf("Merge commit ID %q already exists.", p.id))
	}
	shape := p.shape
	if shape == "" {
		shape = merged
	}
	return b.append(commit{
		id: p.id, parents: []int{currentHead, otherHead}, kind: merged, shape: shape, tags: p.tags,
	})
}

func (b *builder) cherryPick(p properties) *syntax.Error {
	picked, exists := b.commitByID[p.id]
	if !exists {
		return semantic(fmt.Sprintf("Cherry-pick needs an existing source commit ID, got %q.", p.id))
	}
	source := b.commits[picked]
	if source.branch == b.current {
		return semantic("The cherry-picked commit is already on the current branch.")
	}
	head := b.branches[b.current].head
	if head == noCommit {
		return semantic("The current branch needs a commit before cherry-picking.")
	}
	if source.kind == merged && p.parent == "" {
		return semantic("Cherry-picking a merge requires an immediate parent commit ID.")
	}
	if p.parent != "" && !slices.ContainsFunc(source.parents, func(parent int) bool {
		return b.commits[parent].id == p.parent
	}) {
		return semantic("Cherry-pick parent is not an immediate parent of the source commit.")
	}
	tags := p.tags
	if len(tags) == 0 {
		tag := "cherry-pick:" + p.id
		if source.kind == merged {
			tag += "|parent:" + p.parent
		}
		tags = []string{tag}
	}
	return b.append(commit{
		message: source.message, parents: []int{head}, picked: picked,
		kind: cherryPick, shape: cherryPick, tags: tags,
	})
}

func (b *builder) append(c commit) *syntax.Error {
	edges := len(c.parents)
	if c.kind == cherryPick {
		edges++
	}
	if b.edges+edges > b.maxEdges {
		return &syntax.Error{Code: syntax.CodeLimit, Message: fmt.Sprintf("Git graph has more than %d edges.", b.maxEdges)}
	}
	b.edges += edges
	c.customID = c.id != ""
	if !c.customID {
		c.id = b.nextID()
	}
	c.branch = b.current
	index := len(b.commits)
	b.commits = append(b.commits, c)
	b.branches[b.current].head = index
	// Parent indices preserve existing history if a later commit reuses a display ID.
	b.commitByID[c.id] = index
	return nil
}

func (b *builder) nextID() string {
	sequence := len(b.commits)
	const step uint32 = 0x9e3779b1
	for salt := uint32(sequence + 1); ; salt += step {
		id := fmt.Sprintf("%d-%07x", sequence, (salt*step)>>4)
		if _, exists := b.commitByID[id]; !exists {
			return id
		}
	}
}
