package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// grammarOutputs are the files that both internal/grammargen and gen's grammar write, while the Go generator is kept to prove the
// port byte for byte.
var grammarOutputs = []string{
	"self/ast/nodes_gen.maxon", "self/syntax/tokens_gen.maxon", "self/syntax/parser_gen.maxon", "convert/reserved_gen.maxon",
}

// grammarSameAsGo proves gen's grammar the Go generator's port: run after the Go generators have written the files, gen writes
// the same bytes over them; with the files deleted, gen grammar alone writes them again with the same bytes; and for each grammar of
// grammarPortCases both generators refuse it with the same message, or both write the same files.
func grammarSameAsGo(gen string) error {
	goSums, err := fileHashes(grammarOutputs)
	if err != nil {
		return err
	}
	if err := quiet(nil, gen); err != nil {
		return err
	}
	if err := sameHashes(goSums, "gen"); err != nil {
		return err
	}
	for _, path := range grammarOutputs {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	if err := quiet(nil, gen, "grammar"); err != nil {
		return err
	}
	if err := sameHashes(goSums, "gen grammar from scratch"); err != nil {
		return err
	}
	return grammarCasesSameAsGo(gen)
}

// sameHashes fails naming the first grammar output whose bytes are no longer the Go's.
func sameHashes(goSums map[string][32]byte, what string) error {
	sums, err := fileHashes(grammarOutputs)
	if err != nil {
		return err
	}
	for _, path := range grammarOutputs {
		if sums[path] != goSums[path] {
			return fmt.Errorf("%s wrote %s other than internal/grammargen writes it", what, path)
		}
	}
	return nil
}

// fileHashes is the content hash of each file.
func fileHashes(paths []string) (map[string][32]byte, error) {
	sums := map[string][32]byte{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		sums[path] = sha256.Sum256(data)
	}
	return sums, nil
}

// grammarCasesSameAsGo runs both generators on each grammar of grammarPortCases, each in a tree of its own where the grammar is
// self/syntax/Maxon.g4, and fails naming the first grammar they disagree on.
func grammarCasesSameAsGo(gen string) error {
	dir, err := os.MkdirTemp("", "grammarport")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	goGen := filepath.Join(dir, "grammargen"+filepath.Ext(gen))
	if err := quiet(nil, "go", "build", "-o", goGen, "./internal/grammargen"); err != nil {
		return err
	}
	problems := make([]error, len(grammarPortCases))
	var wg sync.WaitGroup
	for i, src := range grammarPortCases {
		wg.Go(func() { problems[i] = grammarCaseSameAsGo(gen, goGen, filepath.Join(dir, fmt.Sprint(i)), src) })
	}
	wg.Wait()
	for i, problem := range problems {
		if problem != nil {
			return fmt.Errorf("the grammar %q: %w", grammarPortCases[i], problem)
		}
	}
	return nil
}

// grammarCaseSameAsGo runs both generators on the grammar src in the tree, the Go one from its own directory, from which it
// names the grammar ../../self/syntax/Maxon.g4.
func grammarCaseSameAsGo(gen, goGen, tree, src string) error {
	goDir := filepath.Join(tree, "internal", "grammargen")
	for _, d := range []string{"self/syntax", "self/ast", "convert", "internal/grammargen"} {
		if err := os.MkdirAll(filepath.Join(tree, d), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "self", "syntax", "Maxon.g4"), []byte(src), 0o644); err != nil {
		return err
	}
	goMessage, goErr := output(nil, goDir, goGen)
	goFiles, err := takeGrammarOutputs(tree)
	if err != nil {
		return err
	}
	genMessage, genErr := output(nil, tree, gen, "grammar")
	genFiles, err := takeGrammarOutputs(tree)
	if err != nil {
		return err
	}
	goMessage = strings.TrimPrefix(strings.TrimSpace(goMessage), "grammargen: ")
	genMessage = strings.TrimPrefix(strings.TrimSpace(genMessage), "gen grammar: ")
	switch {
	case (goErr == nil) != (genErr == nil):
		return fmt.Errorf("internal/grammargen says %q (%v) and gen grammar %q (%v)", goMessage, goErr, genMessage, genErr)
	case goMessage != genMessage:
		return fmt.Errorf("internal/grammargen says %q and gen grammar %q", goMessage, genMessage)
	}
	for _, path := range grammarOutputs {
		if goFiles[path] != genFiles[path] {
			return fmt.Errorf("gen grammar writes %s other than internal/grammargen", path)
		}
	}
	return nil
}

// takeGrammarOutputs reads and removes the grammar outputs written in the tree, by their path from its root.
func takeGrammarOutputs(tree string) (map[string]string, error) {
	files := map[string]string{}
	for _, path := range grammarOutputs {
		full := filepath.Join(tree, filepath.FromSlash(path))
		data, err := os.ReadFile(full)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files[path] = string(data)
		if err := os.Remove(full); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// grammarPortCases are grammars that one problem each refuses, a case of each problem the generator finds, and small grammars
// that it generates.
var grammarPortCases = []string{
	"grammar G;\na : b ;\n",
	"grammar G;\na : 'x' ;\na : 'y' ;\n",
	"grammar G;\na : '$' ;\n",
	"grammar G;\na : x='p' | x=b ;\nb : 'q' ;\n",
	"grammar G;\na : 'p' | 'p' ;\n",
	"grammar G;\na : x=a 'p' ;\n",
	"grammar G;\na : 'p' ;\n@ast::Nothing {\n}\n",
	"grammar G;\na : 'p' ;\n@ast::A {\n\tX Slot[]\n}\n",
	"grammar G;\nh returns [string v] : w='p' ;\n",
	"grammar G;\nA : 'x' ;\nB : 'x' ;\n",
	"grammar G;\nA : 'x'* ;\n",
	"grammar G;\nA : 'x' .*? 'y' ;\n",
	"grammar G;\na : W ;\nW : ' ' -> skip ;\n",
	"grammar G;\na : b^ ;\nb : 'x' ;\n",
	"grammar G;\na : {ok}? 'p' ;\n",
	"grammar G;\nA : 'x' -> more ;\n",
	"grammar G;\na : 'p' x=Digits ;\nDigits : [0-9]+ ;\n",
	"grammar G;\na : 'p' ;\n@ast::A {\n\tX Go = 1\n}\n",
	"grammar G;\n@ast::Structs { B }\na : 'p' b=b ;\nb : 'q' ;\n",
	"grammar G;\n@ast::Structs { Nothing }\na : 'p' ;\n",
	"grammar G;\n/** open\na : 'p' ;\n",
	"grammar G;\n/* open\na : 'p' ;\n",
	"grammar G;\na : 'p ;\n",
	"grammar G;\na returns [int x : 'p' ;\n",
	"grammar G;\na : 'p' $ ;\n",
	"grammar G;\na : 'p' \xc3\xa9 ;\n",
	"grammar G;\ntokens { /** open, B }\na : 'p' ;\n",
	"grammar G;\n'x'\n",
	"grammar G;\na : 'p' ) ;\n",
	"grammar X\na : 'p' ;\n",
	"grammar G;\n@ast::A {\n\tX\n}\na : 'p' ;\n",
	"grammar G;\na returns [int] : 'p' ;\n",
	"grammar G;\na : x={p}? 'q' ;\n",
	"grammar G;\na : ('p'){act} ;\n",
	"grammar G;\nA : 'x'\n",
	"grammar G;\nA : '' ;\n",
	"grammar G;\nA : ~a ;\n",
	"grammar G;\nA : 'x' @ ;\n",
	"grammar G;\nA : [z-a] ;\n",
	"grammar G;\nA : 'x' ;\nA : 'y' ;\n",
	"grammar G;\na : 'p' ;\n@ast::A {\n}\n@ast::A {\n}\n",
	"grammar G;\na : Missing ;\n",
	"grammar G;\na : 'p' | 'q' <assoc=right> ;\n",
	"grammar G;\ns : t | u ;\nt : v | w ;\nu : v | w ;\nv : 'a' ;\nw : 'b' ;\n",
	"grammar G;\ns : 'a' # N | 'b' # N2 ;\nt : 'c' # N ;\n",
	"grammar G;\na : x=('p' (q)) ;\nq : 'r' ;\n",
	"grammar G;\na : x=('p' | b) ;\nb : 'q' ;\n",
	"grammar G;\ns : t ;\nt : 'p' ;\n@ast::SBase {\n\tX bool\n}\n@ast::T {\n\tX bool\n}\n",
	"grammar G;\na b=Name? ;\n",
	"grammar G;\nx builds Nope : 'p' ;\n",
	"grammar G;\na : ('p' | ~'q') ;\n",
	"grammar G;\na : Keyword ;\n",
	"grammar G;\n@ast::Structs { B }\ns : a | b ;\na : 'p' ;\nb : 'q' ;\n",
	"grammar G;\na : 'p' x='q'? y='r'? z='s'? w='t'? v='u'? u2='v'? t2='w'? s2='x'? r2='y'? ;\n",
	"grammar G;\na : 'p' x=('a'|'b') y=('c'|'d') z=('e'|'f') ;\n",
	"grammar G;\na : 'p' x=Name ;\n@ast::A {\n\tY Slot[C]\n\tZ Slot[D]\n}\nName : [a-z]+ ;\n",
	"grammar G;\na : 'p' x=Integer ;\n@ast::A {\n\tB I128\n\tC I128\n\tD I128\n\tE I128\n\tF I128\n\tG I128\n\tH I128\n\tI I128\n\tJ I128\n}\nInteger : [0-9]+ ;\n",
	"grammar G;\n@ast::Structs { A }\na : 'p' id=Name ;\nName : [a-z]+ ;\n",
	"grammar G;\n@ast::Structs { A }\na : 'p' if=Name ;\nName : [a-z]+ ;\n",
	"grammar G;\nh returns [Weird v] : v=Name ;\nName : [a-z]+ ;\n",
	"grammar G;\na : x=Name ;\n@ast::A {\n\tX Word\n}\nb : y='p' ;\nName : [a-z]+ ;\n",
	"grammar G;\ns : s '+' s # Add | 'x' # X | s '+' 'y' # Y ;\nPlus : '+' ;\n",
	"grammar G;\ns : s '+' s | 'x' # X ;\nPlus : '+' ;\n",
	"grammar G;\ns : s 'q'? s # Opt | 'x' # X ;\n",
	"grammar G;\nnameExpr : 'p' ;\n",
	"grammar G;\n@ast::Structs { A }\na : 'p' x+=b ;\nb : 'q' ;\n@ast::A {\n\tX []*Weird\n}\n",
	"grammar Tiny;\n\n@ast::Structs { Circle }\n\n/** a shape */\nshape\n    : square\n    | l=shape '+' r=shape # Union\n    ;\n\nsquare : 'square' side=Integer named='named'? tags+=Name* op=('big' | 'small')? ;\n\n@ast::Square {\n\tSide I128\n}\n\ncircle : 'circle' radius=Integer ;\n\n@ast::Circle {\n\tRadius I128\n\tArea I128 = Zero\n}\n\n/** an integer */\nInteger : [0-9]+ ;\n/** a name */\nName : [a-z]+ ;\nPlus : '+' ;\n",
	"grammar T;\n@ast::Structs { }\nthree : 'three' a=Name b=Name c=Name ;\ntwo : 'two' a=Name b=Name ;\nName : [a-z]+ ;\n",
	"grammar T;\n@ast::Structs { Circle }\nshape\n    : square\n    | triangle\n    ;\nsquare : 'square' side=Name ;\ntriangle : 'triangle' side=Name ;\n@ast::Square {\n\tInfo Slot[Sides]\n}\ncircle : 'circle' radius=Name ;\n@ast::Circle {\n\tInfo Slot[Sides]\n\tRing Slot[Rings]\n}\nName : [a-z]+ ;\n",
	"grammar T;\ncall : callee=Name ^'(' arg=neg ')' ;\nneg : op=('-'^ | 'not') v=Integer ;\n@ast::Neg {\n\tV I128\n}\nName : [a-z]+ ;\nInteger : [0-9]+ ;\nLParen : '(' -> noSpaceAfter ;\nRParen : ')' -> noSpaceBefore ;\nMinus : '-' ;\n",
	"grammar T;\nstmt : assign | call ;\nassign : target=expr '=' value=expr ;\ncall : e=expr ;\nexpr : name=Name ;\nName : [a-z]+ ;\nAssign : '=' ;\n",
	"grammar T;\ncall : callee=Name ({atBinding}? 'with' bound=Name)? ;\nName : [a-z]+ ;\n",
	"grammar G;\na : 'if' 'in' n=Name i=Integer '=' '==' ;\n@ast::A {\n\tI I128\n}\n/** a name */\nName : [a-z]+ ;\n/** an integer */\nInteger : [0-9]+ | '0x' [0-9a-f]+ ;\nAssign : '=' ;\nEqEq : '==' ;\n/** a comment */\nComment : '/*' (~'*' | '*'+ ~[*/])* '*'+ '/' -> skip ;\nSlash : '/' ;\n",
	"grammar T;\n@ast::Structs { Holder }\nholder : 'if' (rest+=Name | 'else' rest=names) ;\nnames returns [[]string list] : list+=Name (',' list+=Name)* ;\nName : [a-z]+ ;\nComma : ',' ;\n",
	"grammar T;\nboth : 'both' xs+=Name* 'and' ys+=Name* ;\nName : [a-z]+ ;\n",
}
