package main

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// SrcFile is a source file shown in the lab and linked from the READMEs.
type SrcFile struct {
	Path string `json:"path"` // repo-relative
	Kind string `json:"kind"` // impl, example, adapter, heavy
	Code string `json:"code"`
}

// PkgInfo is what gencat extracts from one Go package directory.
type PkgInfo struct {
	Name     string
	Doc      string // raw package doc text
	DocHTML  string
	DocMD    string
	Synopsis string
	Files    []SrcFile // non-test files
	Examples []SrcFile // one per Example function
}

// readPkg parses the non-test files of dir (not subdirectories) and the
// Example functions of its _test.go files.
func readPkg(fsys fs.FS, dir string) (*PkgInfo, error) {
	ents, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	var files []*ast.File
	info := &PkgInfo{}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, n := range names {
		p := path.Join(dir, n)
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(fset, p, src, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(n, "_test.go") {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Recv != nil || !strings.HasPrefix(fd.Name.Name, "Example") {
					continue
				}
				start := fd.Pos()
				if fd.Doc != nil {
					start = fd.Doc.Pos()
				}
				code := string(src[fset.Position(start).Offset:fset.Position(fd.End()).Offset])
				info.Examples = append(info.Examples, SrcFile{Path: p, Kind: "example", Code: code})
			}
			continue
		}
		files = append(files, f)
		info.Files = append(info.Files, SrcFile{Path: p, Kind: "impl", Code: string(src)})
	}
	if len(files) == 0 {
		return nil, fs.ErrNotExist
	}
	pkg, err := doc.NewFromFiles(fset, files, "github.com/CalmAfterReboot/bls-algo-lab/"+dir)
	if err != nil {
		return nil, err
	}
	info.Name = pkg.Name
	info.Doc = pkg.Doc
	info.DocHTML = string(pkg.HTML(pkg.Doc))
	info.DocMD = string(pkg.Markdown(pkg.Doc))
	info.Synopsis = pkg.Synopsis(pkg.Doc)
	return info, nil
}

// verifiedNote returns the "Verified against ..." paragraph of an adapter's
// package doc, or the whole doc if there is no such paragraph.
func verifiedNote(docText string) string {
	for _, para := range strings.Split(docText, "\n\n") {
		if strings.HasPrefix(strings.TrimSpace(para), "Verified against") {
			return strings.Join(strings.Fields(para), " ")
		}
	}
	return strings.Join(strings.Fields(docText), " ")
}
