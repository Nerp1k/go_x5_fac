package processor

import (
	"path/filepath"
	"testing"
)

func TestAnalyzeFile(t *testing.T) {
	path := filepath.Join("..", "testdata", "orders-a.txt")
	got := analyzeFile(path)
	if got.Err != nil || got.Path != path || got.Lines != 3 || got.Words != 5 {
		t.Fatalf("результат = %+v, ожидаем этот путь, 3 строки и 5 слов", got)
	}
}

func TestProcessFiles(t *testing.T) {
	paths := []string{
		filepath.Join("..", "testdata", "orders-a.txt"),
		filepath.Join("..", "testdata", "orders-b.txt"),
		filepath.Join("..", "testdata", "empty.txt"),
	}
	want := map[string][2]int{
		paths[0]: {3, 5},
		paths[1]: {2, 4},
		paths[2]: {0, 0},
	}

	for got := range ProcessFiles(paths, 2) {
		stats, found := want[got.Path]
		if !found {
			t.Fatalf("лишний результат для %q", got.Path)
		}
		if got.Err != nil || got.Lines != stats[0] || got.Words != stats[1] {
			t.Fatalf("для %q получили %+v, ожидаем строк и слов %v", got.Path, got, stats)
		}
		delete(want, got.Path)
	}
	if len(want) > 0 {
		t.Fatalf("не получены результаты: %v", want)
	}
}

func TestProcessFilesMissing(t *testing.T) {
	okPath := filepath.Join("..", "testdata", "orders-b.txt")
	badPath := filepath.Join("..", "testdata", "no-such-file.txt")

	var gotOK, gotErr int
	for result := range ProcessFiles([]string{okPath, badPath}, 2) {
		switch result.Path {
		case okPath:
			gotOK++
			if result.Err != nil || result.Lines != 2 || result.Words != 4 {
				t.Fatalf("для %q получили %+v, ожидаем 2 строки и 4 слова без ошибки", okPath, result)
			}
		case badPath:
			gotErr++
			if result.Err == nil {
				t.Fatalf("для %q ожидаем ошибку, получили %+v", badPath, result)
			}
		default:
			t.Fatalf("лишний результат для %q", result.Path)
		}
	}
	if gotOK != 1 || gotErr != 1 {
		t.Fatalf("получено результатов: существующий %d, отсутствующий %d, ожидаем по одному", gotOK, gotErr)
	}
}
