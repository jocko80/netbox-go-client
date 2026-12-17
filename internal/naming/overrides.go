package naming

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// LoadOverrides читает текстовый файл «улица=код» построчно (как .env).
//
// Пример:
//
//	# комментарий — строки с '#' в начале пропускаются
//	новомосковская=nmsk2
//	бульвар победы=blvpbd
//	тестовая=tst
//
// Правила:
//   - пустые строки и строки с '#' — пропускаются;
//   - разделитель — первый '=', значение может содержать '=';
//   - ключ/значение — TrimSpace + ToLower;
//   - BOM в начале файла снимается (Excel/Notepad++);
//   - ключи — БЕЗ типа улицы ("проспект ленина" не сработает);
//   - ошибка на: строке без '=', пустом ключе, пустом значении, дубле
//     после нормализации;
//   - пустой файл (только комментарии) → nil map, не ошибка.
func LoadOverrides(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open overrides file: %w", err)
	}
	defer f.Close()

	overrides := make(map[string]string)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		raw := scanner.Text()
		if lineNum == 1 {
			raw = strings.TrimPrefix(raw, "\ufeff")
		}
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return nil, fmt.Errorf("%s:%d: ожидалось 'улица=код', получено %q",
				path, lineNum, line)
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.ToLower(strings.TrimSpace(line[eq+1:]))
		if key == "" {
			return nil, fmt.Errorf("%s:%d: пустой ключ", path, lineNum)
		}
		if val == "" {
			return nil, fmt.Errorf("%s:%d: пустое значение для %q", path, lineNum, key)
		}
		if prev, dup := overrides[key]; dup {
			return nil, fmt.Errorf("%s:%d: дубль ключа %q (уже %q)",
				path, lineNum, key, prev)
		}
		overrides[key] = val
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read overrides file %s: %w", path, err)
	}
	if len(overrides) == 0 {
		return nil, nil
	}
	return overrides, nil
}
