module github.com/CalmAfterReboot/bls-algo-lab/heavy/hashicorp

go 1.26.0

require (
	github.com/CalmAfterReboot/bls-algo-lab v0.0.0
	github.com/hashicorp/memberlist v0.7.0
	github.com/hashicorp/raft v1.8.0
)

replace github.com/CalmAfterReboot/bls-algo-lab => ../..
