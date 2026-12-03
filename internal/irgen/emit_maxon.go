package main

import (
	"fmt"
	"slices"
	"strings"
)

// self/ir holds the records as an Instr and a Term of fixed fields, read through a getter per operand of each operation
// (binLeft(x)), with the pools in the hand-written IrFunction. A small field is an Index, and a number a Word.

func maxonConst(o op) string {
	if o.Term {
		return "TermKind.term" + o.Name
	}
	return "Opcode.op" + o.Name
}

func maxonCase(o op) string {
	if o.Term {
		return "term" + o.Name
	}
	return "op" + o.Name
}

func maxonEnumCase(e enum, c enumCase) string { return lowerFirst(e.Prefix) + c.Name }

func maxonFlag(name string) string { return "flag" + name }

func maxonEffect(e effect) string { return "effect" + string(e) }

func maxonRecord(o op) string {
	if o.Term {
		return "Term"
	}
	return "Instr"
}

// maxonVar is the parameter a getter, a printer or a visitor method names its record by.
func maxonVar(o op) string {
	if o.Term {
		return "t"
	}
	return "x"
}

func maxonGetter(o op, x operand) string { return lowerFirst(o.Name) + x.Name }

func maxonHas(o op, x operand) string { return lowerFirst(o.Name) + "Has" + x.Name }

// floatsReader is the function of self/ir that reads a call's float signature out of its function's float pool.
const floatsReader = "callFloats"

// failureReader is the function of self/ir that reads the failure of a checked element entry out of its function's
// failure pool.
const failureReader = "callFailure"

// pooled is whether an operand is no field of the record but held by its function's pool by where its list of registers
// starts.
func pooled(x operand) bool { return x.Kind == kFloats || x.Kind == kFailure }

// maxonFieldType is the Maxon type of a field of a record.
var maxonFieldType = map[field]string{
	fDst: "Reg", fA: "Reg", fB: "Reg", fC: "Index", fImm: "Word", fSub: "Byte", fFlags: "Byte",
	fValue: "Reg", fThen: "BlockID", fElse: "BlockID", fFirst: "Index", fCount: "Index",
	fArgs: "Index", fThenArgs: "Index", fElseArgs: "Index",
}

// maxonType is what a getter of an operand gives, and what its constructor takes, but for a list or a pool index.
func maxonType(x operand) string {
	switch x.Kind {
	case kReg, kErrorReg:
		return "Reg"
	case kSlot, kInt, kBody, kDatum, kFrameBox:
		return "Count"
	case kWord:
		return "Word"
	case kSymbol:
		return "Rt"
	case kEnum:
		return x.Enum
	case kFlag:
		return "bool"
	case kBlock, kFail:
		return "BlockID"
	case kText:
		return "String"
	case kType:
		return "ast.TypeID"
	case kCallee, kRoutine:
		return "ast.FuncID"
	case kTable:
		return "WitnessTable"
	}
	fail(x.Line, "operand %s has no single Maxon type", x.Name)
	return ""
}

func isList(x operand) bool {
	return x.Kind == kRegs || x.Kind == kMoreRegs || x.Kind == kCases || isEdgeArgs(x)
}

func toCount(expr, what string) string {
	return fmt.Sprintf("try %s as Count otherwise panic(\"ir: %s is out of range\")", expr, what)
}

// toField is a count converted to the type of the field that holds it.
func toField(f field, expr, what string) string {
	return fmt.Sprintf("try %s as %s otherwise panic(\"ir: %s is out of range\")", expr, maxonFieldType[f], what)
}

func toWord(expr, what string) string {
	return fmt.Sprintf("try %s as Word otherwise panic(\"ir: %s is out of range\")", expr, what)
}

// maxonRead is the value of an operand that is no list, read from the record v and, for a pool, the function f.
func maxonRead(o op, x operand) string {
	fld := maxonVar(o) + "." + string(x.Field)
	what := lowerFirst(o.Name) + " " + lowerFirst(x.Name)
	switch x.Kind {
	case kReg, kBlock, kWord:
		return fld
	case kInt:
		if x.Field == fSub {
			// A byte is a count that always fits.
			return fld + " as Count"
		}
		return toCount(fld, what)
	case kSlot, kBody, kDatum, kFrameBox:
		return toCount(fld, what)
	case kSymbol:
		return "rtOf(" + toCount(fld, what) + ")"
	case kEnum:
		return lowerFirst(x.Enum) + "Of(" + fld + ")"
	case kFlag:
		return fmt.Sprintf("(%s and %s) != 0", fld, maxonFlag(x.Flag))
	case kFail:
		return fld + " as BlockID"
	case kText:
		return "f.stringAt(" + fld + ")"
	case kType:
		return "f.typeAt(" + fld + ")"
	case kCallee, kRoutine:
		return "f.calleeAt(" + fld + ")"
	case kTable:
		return "f.tableAt(" + fld + ")"
	case kErrorReg:
		return fmt.Sprintf("try %s as Reg otherwise panic(\"ir: %s is out of range\")", fld, what)
	}
	fail(x.Line, "operand %s has no Maxon read", x.Name)
	return ""
}

// maxonPresent is the condition under which an optional operand is there.
func maxonPresent(o op, x operand) string {
	v := maxonVar(o)
	if x.Kind == kRoutine {
		return fmt.Sprintf("%s.%s != noRoutine", v, x.Field)
	}
	if x.Kind == kInt {
		return fmt.Sprintf("%s.%s != 0", v, x.Field)
	}
	return fmt.Sprintf("(%s.flags and %s) != 0", v, maxonFlag(x.Flag))
}

// maxonKindCheck is the guard that opens an accessor of one operation: a record of another kind holds other things in
// the same fields, so reading it would give a wrong value that nothing flags.
func maxonKindCheck(o op, accessor string) string {
	if o.Term {
		return fmt.Sprintf("\tif t.kind != %s 'kind'\n\t\twrongTerm(%q, found: t.kind)\n\tend 'kind'\n", maxonConst(o), accessor)
	}
	return fmt.Sprintf("\tif x.op != %s 'op'\n\t\twrongInstr(%q, found: x.op)\n\tend 'op'\n", maxonConst(o), accessor)
}

// emitMaxonKindNames writes what a failed guard reports: the accessor and the kind of the record it was given.
func emitMaxonKindNames(w *writer) {
	for _, term := range []bool{false, true} {
		what, sel, typ, fn, bad := "an instruction", "op", "Opcode", "opcodeName", "wrongInstr"
		if term {
			what, sel, typ, fn, bad = "a terminator", "kind", "TermKind", "termKindName", "wrongTerm"
		}
		w.p("// %s is the name of the kind of %s.\nexport function %s(%s %s) returns String\n", fn, what, fn, sel, typ)
		for _, o := range ops {
			if o.Term == term {
				w.p("\tif %s == %s '%s'\n\t\treturn %q\n\tend '%s'\n", sel, maxonConst(o), maxonCase(o), o.Name, maxonCase(o))
			}
		}
		w.p("\treturn \"none\"\nend '%s'\n\n", fn)
		w.p("// %s stops the compiler: an accessor was given %s of a kind it does not read.\nexport function %s(accessor String, found %s)\n\tpanic(\"ir: {accessor} was given a {%s(found)}\")\nend '%s'\n\n", bad, what, bad, typ, fn, bad)
	}
}

func emitMaxon() string {
	w := &writer{}
	w.p("%s", header)
	emitMaxonTypes(w)
	emitMaxonRecords(w)
	emitMaxonCtors(w)
	emitMaxonKindNames(w)
	emitMaxonGetters(w)
	emitMaxonQueries(w)
	emitMaxonRegisters(w)
	emitMaxonVisitors(w)
	emitMaxonPrinter(w)
	emitMaxonOpNames(w)
	return strings.TrimRight(w.b.String(), "\n") + "\n"
}

func emitMaxonTypes(w *writer) {
	w.p("// Reg is a virtual register, an index into the registers of its function, or noReg.\nexport typealias Reg = int(-1 to 2147483647)\n\n")
	w.p("// BlockID is a basic block, an index into the blocks of its function, or noBlock.\nexport typealias BlockID = int(-1 to 2147483647)\n\n")
	w.p("// Index is a small field of a record: an index into a pool or a count of one.\nexport typealias Index = int(-1 to 2147483647)\n\n")
	w.p("// Word is a 64-bit number an instruction holds.\nexport typealias Word = int(i64.min to i64.max)\n\n")
	w.p("// FloatMask is which of a call's arguments are floats, a bit for each by its place among them, the first in bit 0.\nexport typealias FloatMask = bits(64)\n\n")
	w.p("// noReg is the destination of a call whose value nothing reads.\nexport let noReg = -1 as Reg\n\n")
	w.p("// noBlock is the failure block of an operation that cannot fail.\nexport let noBlock = -1 as BlockID\n\n")
	w.p("// noRoutine is the routine of a runtime call that stores none.\nexport let noRoutine = -1 as Index\n\n")

	w.p("// Opcode says what an Instr does, which is also what each of its fields means.\nexport enum Opcode\n\topNone\n")
	for _, o := range instrOps() {
		w.p("\t%s\n", maxonCase(o))
	}
	w.p("end 'Opcode'\n\n// TermKind says how a block ends.\nexport enum TermKind\n\ttermNone\n")
	for _, o := range termOps() {
		w.p("\t%s\n", maxonCase(o))
	}
	w.p("end 'TermKind'\n\n")

	for _, e := range enums {
		name := lowerFirst(e.Name)
		w.p("// %s\nexport enum %s\n", e.Doc, e.Name)
		for _, c := range e.Cases {
			w.p("\t%s\n", maxonEnumCase(e, c))
		}
		w.p("end '%s'\n\n", e.Name)
		w.p("// %sText is how the printer writes a %s.\nexport function %sText(v %s) returns String\n", name, e.Name, name, e.Name)
		for _, c := range e.Cases {
			w.p("\tif v == %s.%s '%s'\n\t\treturn %q\n\tend '%s'\n", e.Name, maxonEnumCase(e, c), maxonEnumCase(e, c), c.Text, maxonEnumCase(e, c))
		}
		w.p("\tpanic(\"ir: a %s with no text\")\nend '%sText'\n\n", e.Name, name)
		w.p("// %sCode is the number an instruction holds a %s as, the one Go's %s has.\nexport function %sCode(v %s) returns Byte\n", name, e.Name, e.Name, name, e.Name)
		for i, c := range e.Cases {
			w.p("\tif v == %s.%s '%s'\n\t\treturn %d as Byte\n\tend '%s'\n", e.Name, maxonEnumCase(e, c), maxonEnumCase(e, c), i, maxonEnumCase(e, c))
		}
		w.p("\tpanic(\"ir: a %s with no number\")\nend '%sCode'\n\n", e.Name, name)
		w.p("// %sOf is the %s an instruction holds as a number.\nexport function %sOf(code Byte) returns %s\n\treturn match code 'code'\n", name, e.Name, name, e.Name)
		for i, c := range e.Cases {
			w.p("\t\t%d gives %s.%s\n", i, e.Name, maxonEnumCase(e, c))
		}
		w.p("\t\tdefault panic(\"ir: a number that is no %s\")\n\tend 'code'\nend '%sOf'\n\n", e.Name, name)
	}

	for _, list := range [][]flag{flags, termFlags} {
		for i, f := range list {
			w.p("// %s\nexport let %s = %d as Byte\n\n", strings.Replace(f.Doc, f.Name, maxonFlag(f.Name), 1), maxonFlag(f.Name), 1<<i)
		}
	}

	all := append(append([]effect{}, effects...), effFails)
	for _, e := range all {
		w.p("export let %s = %d as Count\n\n", maxonEffect(e), 1<<effectBit(e))
	}
	for _, term := range []bool{false, true} {
		fn, typ, sel := "opEffects", "Opcode", "op"
		if term {
			fn, typ, sel = "termEffects", "TermKind", "kind"
		}
		w.p("// %s are what an operation does besides reading its operands and writing its result: a sum of effect bits.\nexport function %s(%s %s) returns Count\n", fn, fn, sel, typ)
		emitDispatch(w, sel, opsOf(term), func(w *writer, o op) {
			bits := 0
			for _, e := range opEffects(o) {
				bits |= 1 << effectBit(e)
			}
			w.p("\tif %s == %s '%s'\n\t\treturn %d\n\tend '%s'\n", sel, maxonConst(o), maxonCase(o), bits, maxonCase(o))
		})
		w.p("\tpanic(\"ir: an operation of no kind has no effects\")\nend '%s'\n\n", fn)
	}
}

func emitMaxonRecords(w *writer) {
	for _, term := range []bool{false, true} {
		rec, sel, typ, fields := "Instr", "op", "Opcode", instrFields
		doc := "// Instr is one instruction, a record of fixed fields whose meaning its opcode says; what does not fit in it is in\n// the pools of its function, which c and a range of a and b index.\n"
		if term {
			rec, sel, typ, fields = "Term", "kind", "TermKind", termFields
			doc = "// Term is how a block ends, a record of fixed fields like an instruction.\n"
		}
		w.p("%sexport type %s\n\texport var %s as %s\n", doc, rec, sel, typ)
		var inits []string
		inits = append(inits, sel+": "+sel)
		for _, f := range fields {
			w.p("\texport var %s as %s\n", f, maxonFieldType[f])
			// An operation with no result defines no register, which code that finds definitions by dst relies on.
			if f == "dst" {
				inits = append(inits, string(f)+": noReg")
				continue
			}
			inits = append(inits, fmt.Sprintf("%s: 0 as %s", f, maxonFieldType[f]))
		}
		w.p("\n\texport static function make(%s %s) returns %s\n\t\treturn %s{%s}\n\tend 'make'\nend '%s'\n\n", sel, typ, rec, rec, strings.Join(inits, ", "), rec)
		w.p("export typealias %sList = Array with %s\n\n", rec, rec)
	}
}

// maxonParams are the parameters of a constructor for an operand, and maxonSets what it stores.
func maxonParams(x operand) []string {
	n := lowerFirst(x.Name)
	switch x.Kind {
	case kRegs:
		return []string{n + "Start Reg", n + "Count Reg"}
	case kMoreRegs, kMoreEdgeArgs:
		return []string{n + "Count Index"}
	case kEdgeArgs:
		return []string{n + "Start Index", n + "Count Index"}
	case kCases:
		return []string{n + "First Index", n + "Count Index"}
	case kText, kType, kCallee, kRoutine, kTable:
		return []string{n + " Index"}
	case kFloats, kFailure:
		// The builder puts it in the function's pool, which no record holds.
		return nil
	}
	return []string{n + " " + maxonType(x)}
}

func maxonSets(w *writer, o op, x operand) {
	n := lowerFirst(x.Name)
	what := lowerFirst(o.Name) + " " + n
	setFlag := func(cond string) {
		w.p("\tif %s '%s'\n\t\tr.flags = r.flags or %s\n\tend '%s'\n", cond, n, maxonFlag(x.Flag), n)
	}
	switch x.Kind {
	case kReg, kBlock, kWord, kText, kType, kCallee, kRoutine, kTable:
		w.p("\tr.%s = %s\n", x.Field, n)
	case kRegs, kEdgeArgs:
		w.p("\tr.%s = %sStart\n\tr.%s = %sCount\n", x.Field, n, x.Count, n)
	case kCases:
		w.p("\tr.%s = %sFirst\n\tr.%s = %sCount\n", x.Field, n, x.Count, n)
	case kMoreRegs, kMoreEdgeArgs:
		w.p("\tr.%s = %sCount\n", x.Field, n)
	case kSlot, kInt, kBody, kDatum, kFrameBox:
		w.p("\tr.%s = %s\n", x.Field, toField(x.Field, n, what))
	case kSymbol:
		w.p("\tr.%s = %s\n", x.Field, toWord("rtCode("+n+")", what))
	case kEnum:
		w.p("\tr.%s = %sCode(%s)\n", x.Field, lowerFirst(x.Enum), n)
	case kFlag:
		setFlag(n)
	case kFail:
		w.p("\tr.%s = %s as Index\n", x.Field, n)
		if x.Flag != "" {
			setFlag(n + " != noBlock")
		}
	case kErrorReg:
		w.p("\tif %s != noReg '%s'\n\t\tr.flags = r.flags or %s\n\t\tr.%s = %s as Word\n\tend '%s'\n", n, n, maxonFlag(x.Flag), x.Field, n, n)
	case kFloats, kFailure:
	default:
		fail(x.Line, "operand %s has no Maxon constructor", x.Name)
	}
}

// emitMaxonCtors writes a constructor of each operation. One whose edges can pass arguments has two: newX, whose edges
// pass none, as almost every edge does, and newXWith, which takes them.
func emitMaxonCtors(w *writer) {
	for _, o := range ops {
		emitMaxonCtor(w, o, "new"+o.Name, false)
		if slices.ContainsFunc(o.Operands, isEdgeArgs) {
			emitMaxonCtor(w, o, "new"+o.Name+"With", true)
		}
	}
}

func emitMaxonCtor(w *writer, o op, name string, withArgs bool) {
	var params []string
	if o.Result != noResult {
		params = append(params, "dst Reg")
	}
	for _, x := range o.Operands {
		if isEdgeArgs(x) && !withArgs {
			continue
		}
		params = append(params, maxonParams(x)...)
	}
	doc := o.Doc
	if slices.ContainsFunc(o.Operands, isEdgeArgs) && !withArgs {
		doc += " Its edges pass no arguments; new" + o.Name + "With takes them."
	}
	w.p("// %s\nexport function %s(%s) returns %s\n\tvar r = %s.make(%s)\n", doc, name, strings.Join(params, ", "), maxonRecord(o), maxonRecord(o), maxonConst(o))
	if o.Result != noResult {
		w.p("\tr.dst = dst\n")
	}
	for _, x := range o.Operands {
		if isEdgeArgs(x) && !withArgs {
			continue
		}
		maxonSets(w, o, x)
	}
	w.p("\treturn r\nend '%s'\n\n", name)
}

func emitMaxonGetters(w *writer) {
	for _, o := range ops {
		v, rec := maxonVar(o), maxonRecord(o)
		for i, x := range o.Operands {
			if isList(x) {
				startField, countField := string(x.Field), string(x.Count)
				start := fmt.Sprintf("%s.%s", v, startField)
				count := fmt.Sprintf("%s.%s", v, countField)
				if x.Kind == kMoreRegs || x.Kind == kMoreEdgeArgs {
					prev := listBefore(o, i)
					start = fmt.Sprintf("%sStart(%s) + %sCount(%s)", maxonGetter(o, prev), v, maxonGetter(o, prev), v)
					count = fmt.Sprintf("%s.%s", v, x.Field)
				}
				g := maxonGetter(o, x)
				what := lowerFirst(o.Name) + " " + lowerFirst(x.Name)
				w.p("// %sStart is where the %s of a%s %s start in their pool.\nexport function %sStart(%s %s) returns Count\n", g, lowerFirst(x.Name), article(o.Name), o.Name, g, v, rec)
				if x.Kind == kMoreRegs || x.Kind == kMoreEdgeArgs {
					// The getters it adds up check the kind.
					w.p("\treturn try %s otherwise panic(\"ir: %s is out of range\")\nend '%sStart'\n\n", start, what, g)
				} else {
					w.p("%s\treturn %s\nend '%sStart'\n\n", maxonKindCheck(o, g+"Start"), toCount(start, what), g)
				}
				w.p("// %sCount is how many %s a%s %s has.\nexport function %sCount(%s %s) returns Count\n%s\treturn %s\nend '%sCount'\n\n",
					g, lowerFirst(x.Name), article(o.Name), o.Name, g, v, rec, maxonKindCheck(o, g+"Count"), toCount(count, what), g)
				continue
			}
			if pooled(x) {
				// One reader reads each pool (floatsReader, failureReader).
				continue
			}
			g := maxonGetter(o, x)
			params := v + " " + rec
			if usesPool(x) {
				params = "f IrFunction, " + params
			}
			if optional(x) {
				w.p("export function %s(%s) returns bool\n%s\treturn %s\nend '%s'\n\n", maxonHas(o, x), v+" "+rec, maxonKindCheck(o, maxonHas(o, x)), maxonPresent(o, x), maxonHas(o, x))
				w.p("export function %s(%s) returns Option with %s\n\tif not %s '%s'\n\t\treturn Option.none\n\tend '%s'\n\treturn Option.some(%s)\nend '%s'\n\n",
					g, params, maxonType(x), maxonHas(o, x)+"("+v+")", "absent", "absent", maxonRead(o, x), g)
				continue
			}
			w.p("export function %s(%s) returns %s\n%s\treturn %s\nend '%s'\n\n", g, params, maxonType(x), maxonKindCheck(o, g), maxonRead(o, x), g)
		}
	}
}

func emitMaxonQueries(w *writer) {
	w.p("// instrDef is the register an instruction writes, if it writes one.\nexport function instrDef(x Instr) returns Option with Reg\n")
	emitDispatch(w, "x.op", instrOps(), func(w *writer, o op) {
		w.p("\tif x.op == %s '%s'\n", maxonConst(o), maxonCase(o))
		switch o.Result {
		case valueResult:
			w.p("\t\treturn Option.some(x.dst)\n")
		case optionalResult:
			w.p("\t\tif x.dst == noReg 'none'\n\t\t\treturn Option.none\n\t\tend 'none'\n\t\treturn Option.some(x.dst)\n")
		case noResult:
			w.p("\t\treturn Option.none\n")
		}
		w.p("\tend '%s'\n", maxonCase(o))
	})
	w.p("\tpanic(\"ir: an instruction has no opcode\")\nend 'instrDef'\n\n")

	w.p("// instrFail is the block an instruction goes to when its check fails, if it has one.\nexport function instrFail(x Instr) returns Option with BlockID\n")
	emitDispatch(w, "x.op", instrOps(), func(w *writer, o op) {
		w.p("\tif x.op == %s '%s'\n", maxonConst(o), maxonCase(o))
		x, ok := failOperand(o)
		switch {
		case !ok:
			w.p("\t\treturn Option.none\n")
		case optional(x):
			w.p("\t\treturn %s(x)\n", maxonGetter(o, x))
		default:
			w.p("\t\treturn Option.some(%s(x))\n", maxonGetter(o, x))
		}
		w.p("\tend '%s'\n", maxonCase(o))
	})
	w.p("\tpanic(\"ir: an instruction has no opcode\")\nend 'instrFail'\n\n")

	// Only the operations that have a check are asked of, and every other one is the answer at the end: a pass asks it of
	// every instruction it visits, and nearly none can fail.
	w.p("// instrCanFail is whether an instruction has a block it goes to when its check fails, which instrFail gives.\nexport function instrCanFail(x Instr) returns bool\n")
	var checked []op
	for _, o := range instrOps() {
		if _, ok := failOperand(o); ok {
			checked = append(checked, o)
		}
	}
	emitDispatch(w, "x.op", checked, func(w *writer, o op) {
		x, _ := failOperand(o)
		w.p("\tif x.op == %s '%s'\n", maxonConst(o), maxonCase(o))
		if optional(x) {
			w.p("\t\treturn %s(x)\n", maxonHas(o, x))
		} else {
			w.p("\t\treturn true\n")
		}
		w.p("\tend '%s'\n", maxonCase(o))
	})
	w.p("\treturn false\nend 'instrCanFail'\n\n")
}

func emitMaxonVisitors(w *writer) {
	for _, term := range []bool{false, true} {
		rec, sel, iface, dispatch, v := "Instr", "op", "InstrVisitor", "visitInstr", "x"
		what := "an instruction has no opcode"
		if term {
			rec, sel, iface, dispatch, v = "Term", "kind", "TermVisitor", "visitTerm", "t"
			what = "a block has no terminator"
		}
		w.p("// %s has a method for every kind of %s, so one added to the table fails the build where it is not handled yet.\nexport interface %s\n", iface, strings.ToLower(rec), iface)
		for _, o := range ops {
			if o.Term == term {
				w.p("\tfunction visit%s(mutates self, f IrFunction, %s %s)\n", o.Name, v, rec)
			}
		}
		w.p("end '%s'\n\n", iface)
		w.p("// %s calls the method of the visitor for the %s of %s.\nexport function %s(mutates visitor V, f IrFunction, %s %s) uses V where V implements %s\n", dispatch, sel, v, dispatch, v, rec, iface)
		emitDispatch(w, v+"."+sel, opsOf(term), func(w *writer, o op) {
			w.p("\tif %s.%s == %s '%s'\n\t\tvisitor.visit%s(f, %s: %s)\n\t\treturn\n\tend '%s'\n", v, sel, maxonConst(o), maxonCase(o), o.Name, v, v, maxonCase(o))
		})
		w.p("\tpanic(\"ir: %s\")\nend '%s'\n\n", what, dispatch)
	}
}

func emitMaxonPrinter(w *writer) {
	for _, term := range []bool{false, true} {
		sel, fn, v := "op", "instrText", "x"
		params := "p ast.Project, tt ast.TypeSlot, reads ast.TypeTable, ft ast.FuncSlot, funcReads ast.FuncTable, f IrFunction, x Instr"
		what := "an instruction has no opcode"
		doc := "// instrText is the text the printer gives an instruction, as Go's InstrString does.\n"
		if term {
			sel, fn, v = "kind", "termText", "t"
			params = "f IrFunction, t Term"
			what = "a block has no terminator"
			doc = "// termText is the text the printer gives a terminator, as Go's TermString does.\n"
		}
		w.p("%sexport function %s(%s) returns String\n", doc, fn, params)
		for _, o := range ops {
			if o.Term != term {
				continue
			}
			w.p("\tif %s.%s == %s '%s'\n", v, sel, maxonConst(o), maxonCase(o))
			maxonPrintOp(w, o)
			w.p("\tend '%s'\n", maxonCase(o))
		}
		w.p("\tpanic(\"ir: %s\")\nend '%s'\n\n", what, fn)
	}
}

// printedHeads are the words an operation's text starts with, as the printer writes them before the first space or
// bracket: every case of an enum and each way a flag may print in it.
func printedHeads(o op) []string {
	heads := []string{""}
	cross := func(options []string) {
		var next []string
		for _, h := range heads {
			for _, s := range options {
				next = append(next, h+s)
			}
		}
		heads = next
	}
	for _, p := range templateParts(o.Text, o.Line) {
		if p.operand == "" {
			if end := strings.IndexAny(p.text, " ("); end >= 0 {
				cross([]string{p.text[:end]})
				return heads
			}
			cross([]string{p.text})
			continue
		}
		switch x := operandOf(o, p.operand); x.Kind {
		case kEnum:
			var texts []string
			for _, c := range enumOf(x.Enum).Cases {
				texts = append(texts, c.Text)
			}
			cross(texts)
		case kFlag:
			cross([]string{"", x.Text})
		default:
			fail(o.Line, "%s starts its text with operand %s, which has no fixed words", o.Name, x.Name)
		}
	}
	return heads
}

// emitMaxonOpNames writes the names an operation may be called by in the text of the IR: each word an operation's text starts
// with, and each of its dotted beginnings (add.u and add, length.array and length).
func emitMaxonOpNames(w *writer) {
	seen := map[string]bool{}
	var names []string
	for _, o := range ops {
		for _, h := range printedHeads(o) {
			for at := 1; at <= len(h); at++ {
				if (at == len(h) || h[at] == '.') && !seen[h[:at]] {
					seen[h[:at]] = true
					names = append(names, h[:at])
				}
			}
		}
	}
	slices.Sort(names)
	w.p("// printedOpNames are the names an operation has in the text of the IR (printIr): the word its line starts with after its\n// result, and each beginning of it that stops before a dot.\nexport function printedOpNames() returns ast.StringList\n\tvar names = ast.StringList.create(0)\n")
	for _, n := range names {
		w.p("\tnames.push(%q)\n", n)
	}
	w.p("\treturn names\nend 'printedOpNames'\n\n")
}

// maxonPrintOp writes the text of one operation: one interpolated string when nothing in it is conditional, and
// otherwise a string that grows by each optional part that is there.
func maxonPrintOp(w *writer, o op) {
	v := maxonVar(o)
	var pending strings.Builder
	started := false
	flush := func() {
		if started {
			if pending.Len() > 0 {
				w.p("\t\ttext = \"{text}%s\"\n", pending.String())
			}
		} else {
			w.p("\t\tvar text = \"%s\"\n", pending.String())
			started = true
		}
		pending.Reset()
	}
	if o.Result != noResult {
		pending.WriteString("{resultText(" + v + ".dst)}")
	}
	for _, p := range templateParts(o.Text, o.Line) {
		if p.operand == "" {
			if strings.ContainsAny(p.text, "{}\"\\") {
				fail(o.Line, "%s prints %q, which a Maxon string cannot hold as it is", o.Name, p.text)
			}
			pending.WriteString(p.text)
			continue
		}
		x := operandOf(o, p.operand)
		switch {
		case x.Kind == kFloats:
			flush()
			w.p("\t\tif %s(f, %s: %s) != 0 '%s'\n\t\t\ttext = \"{text}%s{floatsText(%s(f, %s: %s))}\"\n\t\tend '%s'\n", floatsReader, v, v, lowerFirst(x.Name), x.Text, floatsReader, v, v, lowerFirst(x.Name))
		case x.Kind == kFailure:
			flush()
			w.p("\t\tif %s(f, %s: %s) != noFailure '%s'\n\t\t\ttext = \"{text}%s{failureText(f, at: %s(f, %s: %s))}\"\n\t\tend '%s'\n", failureReader, v, v, lowerFirst(x.Name), x.Text, failureReader, v, v, lowerFirst(x.Name))
		case x.Kind == kFlag:
			flush()
			w.p("\t\tif %s(%s) '%s'\n\t\t\ttext = \"{text}%s\"\n\t\tend '%s'\n", maxonGetter(o, x), v, lowerFirst(x.Name), x.Text, lowerFirst(x.Name))
		case optional(x):
			flush()
			w.p("\t\tif %s(%s) '%s'\n\t\t\ttext = \"{text}%s%s\"\n\t\tend '%s'\n", maxonHas(o, x), v, lowerFirst(x.Name), x.Text, maxonText(o, x, true), lowerFirst(x.Name))
		case isEdgeArgs(x):
			flush()
			w.p("\t\tif %sCount(%s) > 0 '%s'\n\t\t\ttext = \"{text}(%s)\"\n\t\tend '%s'\n", maxonGetter(o, x), v, lowerFirst(x.Name), maxonText(o, x, false), lowerFirst(x.Name))
		default:
			pending.WriteString(maxonText(o, x, false))
		}
	}
	if !started {
		w.p("\t\treturn \"%s\"\n", pending.String())
		return
	}
	flush()
	w.p("\t\treturn text\n")
}

// maxonText is the interpolation that prints an operand, unwrapping an optional one that is there.
func maxonText(o op, x operand, unwrap bool) string {
	v := maxonVar(o)
	get := fmt.Sprintf("%s(%s)", maxonGetter(o, x), v)
	if usesPool(x) {
		get = fmt.Sprintf("%s(f, %s: %s)", maxonGetter(o, x), v, v)
	}
	if unwrap {
		get += ".unwrap()"
	}
	switch x.Kind {
	case kReg, kErrorReg:
		return "%{" + get + "}"
	case kRegs, kMoreRegs, kEdgeArgs, kMoreEdgeArgs:
		g := maxonGetter(o, x)
		return fmt.Sprintf("{f.regsText(%sStart(%s), count: %sCount(%s))}", g, v, g, v)
	case kCases:
		g := maxonGetter(o, x)
		return fmt.Sprintf("{f.casesText(%sStart(%s), count: %sCount(%s))}", g, v, g, v)
	case kSlot:
		return "s{" + get + "}"
	case kInt, kWord, kDatum, kFrameBox:
		return "{" + get + "}"
	case kSymbol:
		return "{rtText(" + get + ")}"
	case kEnum:
		return "{" + lowerFirst(x.Enum) + "Text(" + get + ")}"
	case kBlock, kFail:
		return "b{" + get + "}"
	case kText:
		return "{quote(" + get + ")}"
	case kType:
		return "{ast.typeName(tt, reads: reads, t: " + get + ")}"
	case kCallee, kRoutine:
		return "{funcSymbol(p, tt: tt, reads: reads, ft: ft, funcReads: funcReads, fid: " + get + ")}"
	case kBody:
		return "{f.bodyName(" + get + ")}"
	case kTable:
		return "{" + get + ".symbol}"
	}
	fail(x.Line, "operand %s has no Maxon text", x.Name)
	return ""
}

// emitMaxonRegisters writes what an analysis of registers asks of each operation: the registers it reads, in the order of
// its operands, and the ones it writes.
func emitMaxonRegisters(w *writer) {
	for _, term := range []bool{false, true} {
		fn, v, rec, what := "instrReads", "x", "Instr", "an instruction has no opcode"
		doc := "// instrReads appends the registers an instruction reads to out, in the order of its operands.\n"
		if term {
			fn, v, rec, what = "termReads", "t", "Term", "a block has no terminator"
			doc = "// termReads appends the registers a terminator reads to out, in the order of its operands: its value and the\n// arguments of its edges.\n"
		}
		w.p("%sexport function %s(f IrFunction, %s %s, mutates out RegList)\n", doc, fn, v, rec)
		emitDispatch(w, v+"."+selectorOf(term), opsOf(term), func(w *writer, o op) {
			w.p("\tif %s.%s == %s '%s'\n", v, recordSelector(o), maxonConst(o), maxonCase(o))
			for _, x := range o.Operands {
				g := maxonGetter(o, x)
				switch x.Kind {
				case kReg:
					w.p("\t\tout.push(%s(%s))\n", g, v)
				case kRegs, kMoreRegs, kEdgeArgs, kMoreEdgeArgs:
					w.p("\t\tf.regsInto(%sStart(%s), count: %sCount(%s), out: out)\n", g, v, g, v)
				case kCases:
					w.p("\t\tf.caseArgsInto(%sStart(%s), count: %sCount(%s), out: out)\n", g, v, g, v)
				}
			}
			w.p("\t\treturn\n\tend '%s'\n", maxonCase(o))
		})
		w.p("\tpanic(\"ir: %s\")\nend '%s'\n\n", what, fn)
	}

	w.p("// instrWrites appends the registers an instruction writes to out: its result, and the error of a call that throws.\nexport function instrWrites(x Instr, mutates out RegList)\n")
	emitDispatch(w, "x.op", instrOps(), func(w *writer, o op) {
		w.p("\tif x.op == %s '%s'\n", maxonConst(o), maxonCase(o))
		switch o.Result {
		case valueResult:
			w.p("\t\tout.push(x.dst)\n")
		case optionalResult:
			w.p("\t\tif x.dst != noReg 'value'\n\t\t\tout.push(x.dst)\n\t\tend 'value'\n")
		case noResult:
		}
		for _, x := range o.Operands {
			if x.Kind == kErrorReg {
				w.p("\t\tif %s(x) 'error'\n\t\t\tout.push(%s(x).unwrap())\n\t\tend 'error'\n", maxonHas(o, x), maxonGetter(o, x))
			}
		}
		w.p("\t\treturn\n\tend '%s'\n", maxonCase(o))
	})
	w.p("\tpanic(\"ir: an instruction has no opcode\")\nend 'instrWrites'\n\n")
	emitMaxonRenames(w)
	emitMaxonPools(w)
	emitMaxonRelocations(w)
}

// shiftOf is the helper of self/ir that moves a field of each type by an offset.
var shiftOf = map[string]string{"Reg": "shiftedReg", "Index": "shiftedIndex", "Word": "shiftedWord"}

// emitMaxonRelocations writes what a pass that copies an operation into another function asks of each one: every
// register it reads or writes renamed, every block it goes to renumbered, and every index into a pool of the function
// moved to where the other function's pools hold the first one's.
func emitMaxonRelocations(w *writer) {
	for _, term := range []bool{false, true} {
		fn, v, rec, what := "relocateInstr", "x", "Instr", "an instruction has no opcode"
		doc := "// relocateInstr makes an instruction of one function one of another, as at says: the registers it reads and writes\n// renamed, the block it fails to renumbered, and each index into a pool moved to where the other's pools hold the first's.\n"
		if term {
			fn, v, rec, what = "relocateTerm", "t", "Term", "a block has no terminator"
			doc = "// relocateTerm makes a terminator of one function one of another, as at says: the registers it reads renamed, the\n// blocks it goes to renumbered, and its edges' arguments and its cases moved to where the other's pools hold the first's.\n"
		}
		w.p("%sexport function %s(mutates %s %s, at Relocation)\n", doc, fn, v, rec)
		for _, o := range ops {
			if o.Term != term {
				continue
			}
			w.p("\tif %s.%s == %s '%s'\n", v, recordSelector(o), maxonConst(o), maxonCase(o))
			switch o.Result {
			case valueResult:
				w.p("\t\t%s.dst = renamedReg(at.names, r: %s.dst)\n", v, v)
			case optionalResult:
				w.p("\t\tif %s.dst != noReg 'value'\n\t\t\t%s.dst = renamedReg(at.names, r: %s.dst)\n\t\tend 'value'\n", v, v, v)
			case noResult:
			}
			for _, x := range o.Operands {
				fld := v + "." + string(x.Field)
				shift := func(by string) {
					w.p("\t\t%s = %s(%s, by: at.%s)\n", fld, shiftOf[maxonFieldType[x.Field]], fld, by)
				}
				present := func(body string) {
					if optional(x) {
						w.p("\t\tif %s '%s'\n\t%s\t\tend '%s'\n", maxonPresent(o, x), lowerFirst(x.Name), body, lowerFirst(x.Name))
						return
					}
					w.p("%s", body)
				}
				switch x.Kind {
				case kReg:
					w.p("\t\t%s = renamedReg(at.names, r: %s)\n", fld, fld)
				case kRegs, kEdgeArgs:
					shift("args")
				case kCases:
					shift("cases")
				case kSlot:
					shift("slots")
				case kBody:
					shift("bodies")
				case kFrameBox:
					shift("frameBoxes")
				case kText:
					shift("strings")
				case kType:
					shift("types")
				case kCallee:
					shift("callees")
				case kRoutine:
					present(fmt.Sprintf("\t\t%s = shiftedIndex(%s, by: at.callees)\n", fld, fld))
				case kDatum:
					w.p("\t\t%s = remappedIndex(at.datums, i: %s)\n", fld, fld)
				case kTable:
					w.p("\t\t%s = remappedIndex(at.tables, i: %s)\n", fld, fld)
				case kBlock:
					w.p("\t\t%s = relocatedBlock(at.blocks, b: %s)\n", fld, fld)
				case kFail:
					present(fmt.Sprintf("\t\t%s = relocatedBlock(at.blocks, b: %s as BlockID) as Index\n", fld, fld))
				case kErrorReg:
					present(fmt.Sprintf("\t\t%s = renamedReg(at.names, r: %s) as Word\n", fld, maxonRead(o, x)))
				// The float and failure pools move with the arguments' pool (relocationInto).
				case kMoreRegs, kMoreEdgeArgs, kInt, kWord, kSymbol, kEnum, kFlag, kFloats, kFailure:
				default:
					fail(x.Line, "operand %s of %s has no relocation", x.Name, o.Name)
				}
			}
			w.p("\t\treturn\n\tend '%s'\n", maxonCase(o))
		}
		w.p("\tpanic(\"ir: %s\")\nend '%s'\n\n", what, fn)
	}
}

// emitMaxonPools writes instrPool, the range of args an instruction reads its registers from, which a pass that compares
// two instructions by their operands compares too, since their fields hold only where the range starts and how long it is.
func emitMaxonPools(w *writer) {
	w.p("// instrPool sets start and count to the range of args that x reads registers from, and gives whether it reads any\n// there. An operation's ranges follow one another in args, so they are one range.\nexport function instrPool(x Instr, sets start Count, sets count Count) returns bool\n\tstart = 0\n\tcount = 0\n")
	for _, o := range instrOps() {
		first, last := "", ""
		for _, x := range o.Operands {
			switch x.Kind {
			case kRegs, kEdgeArgs, kMoreRegs, kMoreEdgeArgs:
				if first == "" {
					first = maxonGetter(o, x)
				}
				last = maxonGetter(o, x)
			case kCases:
				fail(x.Line, "operand %s of %s is cases, which instrPool does not give", x.Name, o.Name)
			}
		}
		if first == "" {
			continue
		}
		count := fmt.Sprintf("%sCount(x)", first)
		if last != first {
			count = fmt.Sprintf("try %sStart(x) + %sCount(x) - start otherwise panic(\"ir: a range of args past memory\")", last, last)
		}
		w.p("\tif x.op == %s '%s'\n\t\tstart = %sStart(x)\n\t\tcount = %s\n\t\treturn true\n\tend '%s'\n", maxonConst(o), maxonCase(o), first, count, maxonCase(o))
	}
	w.p("\treturn false\nend 'instrPool'\n\n")
	emitMaxonPoolMoves(w)
}

// emitMaxonPoolMoves writes movePool, which points an instruction's fields at a copy of its range of args placed by
// places further on: a copy of an instruction in its own function reads a range of its own, so renaming the copy's reads
// leaves the original's alone.
func emitMaxonPoolMoves(w *writer) {
	w.p("// movePool makes x, which reads registers from args (instrPool), read them from the range by places further on.\nexport function movePool(mutates x Instr, by Count)\n")
	for _, o := range instrOps() {
		var fields []operand
		for _, x := range o.Operands {
			if x.Kind == kRegs || x.Kind == kEdgeArgs {
				fields = append(fields, x)
			}
		}
		if len(fields) == 0 {
			continue
		}
		w.p("\tif x.op == %s '%s'\n", maxonConst(o), maxonCase(o))
		for _, x := range fields {
			fld := "x." + string(x.Field)
			w.p("\t\t%s = %s(%s, by: by)\n", fld, shiftOf[maxonFieldType[x.Field]], fld)
		}
		w.p("\t\treturn\n\tend '%s'\n", maxonCase(o))
	}
	w.p("\tpanic(\"ir: an instruction that reads no args is given others\")\nend 'movePool'\n\n")
}

// emitMaxonRenames writes what a pass that renames registers or slots asks of each operation: every register it reads
// replaced by the one a table gives, and the slot it names replaced.
func emitMaxonRenames(w *writer) {
	for _, term := range []bool{false, true} {
		fn, v, rec, what := "renameInstrReads", "x", "Instr", "an instruction has no opcode"
		doc := "// renameInstrReads replaces each register r that an instruction reads, in its fields and in args, with names[r].\n"
		pools := "mutates args RegList"
		if term {
			fn, v, rec, what = "renameTermReads", "t", "Term", "a block has no terminator"
			doc = "// renameTermReads replaces each register r that a terminator reads, its value and the arguments of its edges, with\n// names[r].\n"
			pools = "mutates args RegList, cases CaseList"
		}
		w.p("%sexport function %s(mutates %s %s, %s, names RegList)\n", doc, fn, v, rec, pools)
		emitDispatch(w, v+"."+selectorOf(term), opsOf(term), func(w *writer, o op) {
			w.p("\tif %s.%s == %s '%s'\n", v, recordSelector(o), maxonConst(o), maxonCase(o))
			for _, x := range o.Operands {
				g := maxonGetter(o, x)
				switch x.Kind {
				case kReg:
					w.p("\t\t%s.%s = renamedReg(names, r: %s.%s)\n", v, x.Field, v, x.Field)
				case kRegs, kMoreRegs, kEdgeArgs, kMoreEdgeArgs:
					w.p("\t\trenameRegs(args, start: %sStart(%s), count: %sCount(%s), names: names)\n", g, v, g, v)
				case kCases:
					w.p("\t\trenameCaseArgs(args, cases: cases, start: %sStart(%s), count: %sCount(%s), names: names)\n", g, v, g, v)
				}
			}
			w.p("\t\treturn\n\tend '%s'\n", maxonCase(o))
		})
		w.p("\tpanic(\"ir: %s\")\nend '%s'\n\n", what, fn)
	}

	w.p("// setInstrSlot makes an instruction that names a slot name the slot slot instead.\nexport function setInstrSlot(mutates x Instr, slot Count)\n")
	for _, o := range instrOps() {
		for _, x := range o.Operands {
			if x.Kind == kSlot {
				w.p("\tif x.op == %s '%s'\n\t\tx.%s = %s\n\t\treturn\n\tend '%s'\n", maxonConst(o), maxonCase(o), x.Field, toField(x.Field, "slot", lowerFirst(o.Name)+" "+lowerFirst(x.Name)), maxonCase(o))
			}
		}
	}
	w.p("\tpanic(\"ir: an instruction that names no slot is given one\")\nend 'setInstrSlot'\n\n")

	w.p("// instrNamesSlot is whether an instruction names a slot, which instrSlot gives.\nexport function instrNamesSlot(x Instr) returns bool\n")
	for _, o := range instrOps() {
		for _, x := range o.Operands {
			if x.Kind == kSlot {
				w.p("\tif x.op == %s then return true\n", maxonConst(o))
			}
		}
	}
	w.p("\treturn false\nend 'instrNamesSlot'\n\n")

	w.p("// instrSlot is the slot an instruction names (instrNamesSlot).\nexport function instrSlot(x Instr) returns Count\n")
	for _, o := range instrOps() {
		for _, x := range o.Operands {
			if x.Kind == kSlot {
				w.p("\tif x.op == %s then return %s(x)\n", maxonConst(o), maxonGetter(o, x))
			}
		}
	}
	w.p("\tpanic(\"ir: an instruction that names no slot is asked for one\")\nend 'instrSlot'\n\n")
}

// selectorOf is the field of a record of terminators when term is set, and of instructions otherwise, that says which
// operation it is.
func selectorOf(term bool) string {
	if term {
		return "kind"
	}
	return "op"
}

// recordSelector is the field of a record that says which operation it is.
func recordSelector(o op) string {
	if o.Term {
		return "kind"
	}
	return "op"
}
