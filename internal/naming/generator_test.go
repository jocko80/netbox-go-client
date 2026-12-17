package naming

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGenerator_Priority(t *testing.T) {
	gen := NewGenerator(map[string]string{
		"тестовая": "tst",
		"ленина":   "len2",
	})

	if got := gen.NodeCode("тестовая", "1"); got != "tst1" {
		t.Errorf("новый: got %q, want tst1", got)
	}
	if got := gen.NodeCode("ленина", "15"); got != "len215" {
		t.Errorf("перезапись: got %q, want len215", got)
	}
	if got := gen.NodeCode("тестовая проспект", "1"); got != "tstpt1" {
		t.Errorf("+суффикс: got %q, want tstpt1", got)
	}
	if got := gen.NodeCode("Тестовая", "1"); got != "tst1" {
		t.Errorf("регистр входа: got %q, want tst1", got)
	}
}

func TestGenerator_IsolatedFromDefault(t *testing.T) {
	gen := NewGenerator(map[string]string{"болдина": "custom"})
	_ = gen.NodeCode("болдина", "1")

	if got := MakeNodeCode("болдина", "1"); got != "bldn1" {
		t.Errorf("глобальное состояние протекло: MakeNodeCode=%q, want bldn1", got)
	}
}

func TestGenerator_NilAndEmptyExtra(t *testing.T) {
	for _, gen := range []*Generator{
		NewGenerator(nil),
		NewGenerator(map[string]string{}),
	} {
		if got := gen.NodeCode("Болдина", "55"); got != "bldn55" {
			t.Errorf("got %q, want bldn29", got)
		}
	}
}

func TestGenerator_IgnoresEmptyExtraValues(t *testing.T) {
	gen := NewGenerator(map[string]string{
		"пусто": "",
		"x":     "y",
		"":      "z",
	})
	if got := gen.NodeCode("x", "1"); got != "y1" {
		t.Errorf("нормализованный ключ: got %q, want y1", got)
	}
	if got := gen.NodeCode("пусто", "1"); got == "" {
		t.Error("пустое значение не должно было примениться")
	}
}

func TestLoadOverrides_Valid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "o.txt")
	body := "# comment\nновомосковская=nmsk2\n\nбульвар победы=blvpbd\nТестовая = TST\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	got, err := LoadOverrides(path)
	if err != nil {
		t.Fatalf("LoadOverrides: %v", err)
	}
	if got["новомосковская"] != "nmsk2" ||
		got["бульвар победы"] != "blvpbd" ||
		got["тестовая"] != "tst" {
		t.Errorf("unexpected: %v", got)
	}
}

func TestLoadOverrides_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(path, []byte("# only comments\n\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := LoadOverrides(path)
	if err != nil {
		t.Fatalf("не ожидалась ошибка: %v", err)
	}
	if got != nil {
		t.Errorf("ожидался nil map, получено %v", got)
	}
}

func TestLoadOverrides_Errors(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"без =":       "новомосковская nmsk2\n",
		"пустой ключ": "=nmsk2\n",
		"пустое знач": "новомосковская=\n",
		"дубль":       "Ленина=a\nленина=b\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".txt")
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatalf("write: %v", err)
			}
			if _, err := LoadOverrides(path); err == nil {
				t.Errorf("ожидалась ошибка для %q", name)
			}
		})
	}
	t.Run("файл не существует", func(t *testing.T) {
		if _, err := LoadOverrides("/nonexistent/overrides.txt"); err == nil {
			t.Error("ожидалась ошибка")
		}
	})
}

func TestLoadOverrides_ValueWithEquals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "eq.txt")
	if err := os.WriteFile(path, []byte("улица=a=b\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := LoadOverrides(path)
	if err != nil {
		t.Fatalf("LoadOverrides: %v", err)
	}
	if got["улица"] != "a=b" {
		t.Errorf("значение с '=': got %q, want a=b", got["улица"])
	}
}
