package x64table

import (
	"slices"
)

// The allocation columns of the table become what the machine IR (self/backend/mir.maxon) asks of a form. A machine
// instruction names a form's register operands in one order: the register it defines first, if it defines one, then
// the register a two-address form reads and writes (which the definition reuses), then the other registers it reads,
// in the order of the encoder's parameters.

// maxMachineOperands is how many register operands a machine instruction has room for (its a, b and c).
const maxMachineOperands = 3

// reservedRegisters are the stack and frame pointers, which no value is given and no form fixes.
var reservedRegisters = []string{"rsp", "rbp"}

// machineLetters are the fields of a machine instruction that hold its register operands, in order.
var machineLetters = []string{"a", "b", "c"}

// registerNumber is a register's number in the allocator's register file: the general registers, then the xmm ones.
func registerNumber(name string) int {
	if i := slices.Index(registers, name); i >= 0 {
		return i
	}
	if i := slices.Index(vectorRegisters, name); i >= 0 {
		return len(registers) + i
	}
	fail("%s is no register", name)
	return 0
}

func maskOf(names []string) uint64 {
	var m uint64
	for _, n := range names {
		m |= 1 << registerNumber(n)
	}
	return m
}

// defOperand is the register operand a form writes, which check has made sure there is at most one of.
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
// order, a memory operand's base among them.
func (f form) uses() []string {
	var out []string
	if d, ok := f.defOperand(); ok && d.access == readWrite {
		out = append(out, d.name)
	}
	for _, o := range f.operands {
		switch {
		case o.kind == kindReg && o.access == read:
			out = append(out, o.name)
		case o.kind == kindMem:
			out = append(out, "base")
		case o.kind == kindMemIndex:
			out = append(out, "base", "index")
		}
	}
	return out
}

// vectorMask has bit i set where register operand i in machine order is an xmm register.
func (f form) vectorMask() int {
	var vector []bool
	if d, ok := f.defOperand(); ok {
		vector = append(vector, d.vector)
	}
	for _, name := range f.uses() {
		at := slices.IndexFunc(f.operands, func(o operand) bool { return o.kind == kindReg && o.name == name })
		vector = append(vector, at >= 0 && f.operands[at].vector)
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

// checkAlloc refuses a form whose allocation columns contradict its operands or one another.
func checkAlloc(f form) {
	checkCommutes(f)
	defs := 0
	for _, o := range f.operands {
		switch {
		case o.kind == kindReg && o.access == accessNone:
			fail("%s: register %s says nothing of whether it is read or written", f.name, o.name)
		case o.kind != kindReg && o.access != accessNone:
			fail("%s: %s is no register and has an access", f.name, o.name)
		case o.access == write || o.access == readWrite:
			defs++
		}
	}
	if defs > 1 {
		fail("%s writes two register operands, and a machine instruction defines one", f.name)
	}
	if f.machineOperands() > maxMachineOperands {
		fail("%s has more register operands than a machine instruction holds", f.name)
	}
	if f.call && f.ret {
		fail("%s is both a call and a return", f.name)
	}
	for _, set := range [][]string{f.fixedUses, f.fixedDefs, f.clobbers} {
		seen := map[string]bool{}
		for _, r := range set {
			registerNumber(r)
			if slices.Contains(reservedRegisters, r) {
				fail("%s fixes %s, which holds the stack or the frame", f.name, r)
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
	_, hasRip := f.withKind(kindRip)
	_, hasRel := f.withKind(kindRel32)
	if hasRip || hasRel {
		for _, o := range f.operands {
			if isImmediate(o.kind) {
				fail("%s has an immediate after the field a reference patches", f.name)
			}
		}
	}
}

func checkCommutes(f form) {
	if f.commutes && (!f.reuses() || f.machineOperands() != maxMachineOperands) {
		fail("%s commutes but is no two-address form with two uses", f.name)
	}
}

func hasPatchField(f form) bool {
	_, rip := f.withKind(kindRip)
	_, rel := f.withKind(kindRel32)
	return rip || rel
}

// rematerializable is whether a form makes its result from its immediate alone: it reads no register, no memory and no
// flag, writes nothing but its result and refers to nothing, so the allocator may write it again before a use instead
// of keeping its result in a register or a spill slot.
func rematerializable(f form) bool {
	d, ok := f.defOperand()
	return ok && d.access == write && len(f.uses()) == 0 && f.effects == noEffects &&
		len(f.fixedUses) == 0 && len(f.fixedDefs) == 0 && len(f.clobbers) == 0 && !f.call && !f.ret && !hasPatchField(f)
}
