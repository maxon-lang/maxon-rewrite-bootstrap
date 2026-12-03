// Package machines lists the instruction sets the backend writes code for, in the order of the targets of the target table
// (self/backend/targets.tsv): the generators of instruction selection (internal/rulegen) and of the machine IR's tables
// (internal/machinegen) read each through internal/isa.
package machines

import (
	"minimaxon/internal/arm64gen/arm64table"
	"minimaxon/internal/isa"
	"minimaxon/internal/x64gen/x64table"
)

// All are the instruction sets, one per target of the target table.
var All = []isa.ISA{x64table.Table, arm64table.Table}

// Pending are the instruction sets of the pending targets (the targets the table does not compile, target.Pending), in their order: each has its table and its
// encoder, and no instruction selection rules yet.
var Pending []isa.ISA
