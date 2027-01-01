module github.com/stephen-mcelhose/distributed-graph-solvers/learn

go 1.27

require (
	github.com/stephen-mcelhose/distributed-graph-solvers/go v0.0.0
	github.com/stephen-mcelhose/star-schur v0.3.1
	github.com/stretchr/testify v1.12.1
	pgregory.net/rapid v1.3.0
)

require (
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/sync v0.25.0 // indirect
)

// Local co-development replace; delete this single line when extracting learn/ to its own repo.
replace github.com/stephen-mcelhose/distributed-graph-solvers/go => ../go
