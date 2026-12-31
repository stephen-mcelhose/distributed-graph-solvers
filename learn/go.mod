module github.com/stephen-mcelhose/distributed-graph-solvers/learn

go 1.27

require github.com/stephen-mcelhose/distributed-graph-solvers/go v0.0.0

require golang.org/x/sync v0.25.0 // indirect

// Local co-development replace; delete this single line when extracting learn/ to its own repo.
replace github.com/stephen-mcelhose/distributed-graph-solvers/go => ../go
