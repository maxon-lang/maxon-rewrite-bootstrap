package arm64table

import (
	"slices"

	"minimaxon/internal/target"
)

// The allocation columns of the table become what the machine IR (self/backend/mir.maxon) asks of a form. A machine
// instruction names a form's register operands in one order: the register it defines first, if it defines one, then
// the register it reads and writes (which the definition reuses), then the other registers it reads, in the order of
// the encoder's parameters.

// maxMachineOperands is how many register operands a machine instruction has room for (its a, b and c).
const maxMachineOperands = 3

// machineLetters are the fields of a machine instruction that hold its register operands, in order.
var machineLetters = []string{"a", "b", "c"}

// registerNumber is a register's number in the allocator's register file: the general registers, then the d ones.
func registerNumber(name string) int {
	n, err := target.Arm64.Number(name)
	if err != nil {
		fail("%v", err)
	}
	return n
}

func maskOf(names []string) uint64 {
	var m uint64
	for _, n := range names {
		m |= 1 << registerNumber(n)
	}
	return m
}

// defOperand is the register operand a form writes, which checkAlloc has made sure there is at most one of.
func (f form) defOperand() (operand, bool) {
	for _, o := range f.operands {
		if o.kind == kindReg && (o.access == write || o.access == readWrite) {
			return o, true
		}
	}
	return operand{}, false
}

func (f form) reuses() bool {
	o, ok := f.defOperand()
	return ok && o.access == readWrite
}

// uses are the names of the registers a form reads in machine order: the reused one first, then the others in operand
// order.
func (f form) uses() []string {
	var out []string
	if d, ok := f.defOperand(); ok && d.access == readWrite {
		out = append(out, d.name)
	}
	for _, o := range f.operands {
		if o.kind == kindReg && o.access == read {
			out = append(out, o.name)
		}
	}
	return out
}

// vectorMask has bit i set where register operand i in machine order is a d register.
func (f form) vectorMask() int {
	var vector []bool
	if d, ok := f.defOperand(); ok {
		vector = append(vector, d.vector)
	}
	for _, name := range f.uses() {
		at := slices.IndexFunc(f.operands, func(o operand) bool { return o.kind == kindReg && o.name == name })
		vector = append(vector, f.operands[at].vector)
	}
	m := 0
	for i, v := range vector {
		if v {
			m |= 1 << i
		}
	}
	return m
}

func (f form) machineOperands() int {
	n := len(f.uses())
	if _, ok := f.defOperand(); ok {
		n++
	}
	return n
}

// checkAlloc refuses a form of the machine IR whose allocation columns contradict its operands or one another.
func checkAlloc(f form) {
	defs := 0
	for _, o := range f.operands {
		if o.access == write || o.access == readWrite {
			defs++
		}
	}
	if defs > 1 {
		fail("%s writes two register operands, and a machine instruction defines one: make it direct", f.name)
	}
	if f.machineOperands() > maxMachineOperands {
		fail("%s has more register operands than a machine instruction holds: make it direct", f.name)
	}
	if f.call && f.ret {
		fail("%s is both a call and a return", f.name)
	}
	reserved := target.Arm64.Reserved
	for _, set := range [][]string{f.fixedUses, f.fixedDefs, f.clobbers} {
		seen := map[string]bool{}
		for _, r := range set {
			registerNumber(r)
			if slices.Contains(reserved, r) {
				fail("%s fixes %s, which is reserved", f.name, r)
			}
			if seen[r] {
				fail("%s names %s twice in one column", f.name, r)
			}
			seen[r] = true
		}
	}
	for _, r := range f.fixedDefs {
		if slices.Contains(f.clobbers, r) {
			fail("%s both gives a result in %s and clobbers it", f.name, r)
		}
	}
}

func hasPatchField(f form) bool {
	for _, o := range f.operands {
		if isPatched(o.kind) {
			return true
		}
	}
	return false
}

// rematerializable is whether a form makes its result from its immediates alone: it reads no register, no memory and
// no flag, writes nothing but its result and refers to nothing, so the allocator may write it again before a use
// instead of keeping its result in a register or a spill slot.
func rematerializable(f form) bool {
	d, ok := f.defOperand()
	return ok && d.access == write && len(f.uses()) == 0 && f.effects == (effects{}) &&
		len(f.fixedUses) == 0 && len(f.fixedDefs) == 0 && len(f.clobbers) == 0 && !f.call && !f.ret && !hasPatchField(f)
}
