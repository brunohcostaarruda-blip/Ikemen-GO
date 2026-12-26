//go:build ios

package main

// Importa ZIPs colocados pelo app Arquivos:
//   Documents/Importar Personagens  e  Documents/Importar Cenarios

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func importPacks() {
	docs := filepath.Join(os.Getenv("HOME"), "Documents")
	record := filepath.Join(docs, "importados.txt")
	for _, kind := range []string{"char", "stage"} {
		folder := "Importar Personagens"
		if kind == "stage" {
			folder = "Importar Cenarios"
		}
		dir := filepath.Join(docs, folder)
		os.MkdirAll(dir, 0755)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".zip") {
				continue
			}
			src := filepath.Join(dir, e.Name())
			names := importZip(src, kind)
			if len(names) == 0 {
				Logcat("IMPORT: nada reconhecido em " + e.Name())
				os.Rename(src, src+".erro")
				continue
			}
			f, err := os.OpenFile(record, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err == nil {
				for _, n := range names {
					f.WriteString(kind + ":" + n + "\n")
				}
				f.Close()
				os.Remove(src)
			}
		}
	}
	registerImports(record)
}

func importZip(path, kind string) (names []string) {
	tmp, err := os.MkdirTemp("", "imp")
	if err != nil {
		return
	}
	defer os.RemoveAll(tmp)
	if unzipSafe(path, tmp) != nil {
		return
	}
	done := map[string]bool{}
	filepath.Walk(tmp, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.EqualFold(filepath.Ext(p), ".def") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		text := strings.ToLower(string(data))
		dir := filepath.Dir(p)
		name := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		if kind == "char" {
			isChar := strings.Contains(text, "[files]") && strings.Contains(text, "sprite") && strings.Contains(text, "anim")
			if !isChar || strings.Contains(text, "[scenedef]") || done[dir] {
				return nil
			}
			// Se houver um .def com o nome da pasta, ele é o principal
			main := filepath.Join(dir, filepath.Base(dir)+".def")
			if _, e := os.Stat(main); e == nil {
				name = filepath.Base(dir)
				p = main
			}
			done[dir] = true
			dest := filepath.Join(sys.baseDir, "chars", name)
			if copyTree(dir, dest) != nil {
				return nil
			}
			copyFile(p, filepath.Join(dest, name+".def"))
			names = append(names, name)
		} else if strings.Contains(text, "[bgdef]") && strings.Contains(text, "[stageinfo]") {
			if copyTree(dir, filepath.Join(sys.baseDir, "stages")) == nil {
				names = append(names, filepath.Base(p))
			}
		}
		return nil
	})
	return
}

func unzipSafe(path, dest string) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		out := filepath.Join(dest, filepath.FromSlash(name))
		if !strings.HasPrefix(out, filepath.Clean(dest)+string(os.PathSeparator)) || strings.HasSuffix(name, "/") {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(out)
		if err == nil {
			_, err = io.Copy(w, in)
			w.Close()
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	if from == to {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
		return err
	}
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func copyTree(from, to string) error {
	return filepath.Walk(from, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		return copyFile(p, filepath.Join(to, rel))
	})
}

// Roda a cada abertura, caso o app tenha restaurado o select.def original
func registerImports(record string) {
	list, err := os.ReadFile(record)
	if err != nil {
		return
	}
	sel := filepath.Join(sys.baseDir, "data", "select.def")
	data, err := os.ReadFile(sel)
	if err != nil {
		return
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for _, rec := range strings.Split(string(list), "\n") {
		kind, name, ok := strings.Cut(strings.TrimSpace(rec), ":")
		if !ok {
			continue
		}
		section, line, file := "[characters]", name+", order=1", filepath.Join("chars", name)
		if kind == "stage" {
			section, line, file = "[extrastages]", "stages/"+name, filepath.Join("stages", name)
		}
		if _, err := os.Stat(filepath.Join(sys.baseDir, file)); err != nil {
			continue
		}
		at, found := -1, false
		for i, l := range lines {
			t := strings.ToLower(strings.TrimSpace(l))
			if t == strings.ToLower(line) {
				found = true
			}
			if at < 0 && t == section {
				at = i + 1
			}
		}
		if found || at < 0 {
			continue
		}
		// Personagens entram antes do "randomselect"
		if kind == "char" {
			for i := at; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "["); i++ {
				if strings.EqualFold(strings.TrimSpace(lines[i]), "randomselect") {
					at = i
					break
				}
			}
		}
		lines = append(lines[:at], append([]string{line}, lines[at:]...)...)
	}
	os.WriteFile(sel, []byte(strings.Join(lines, "\n")), 0644)
}
