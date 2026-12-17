package naming

import (
	"strings"
	"unicode"
)

// Generator строит коды узлов с учётом дополнительных сокращений улиц.
//
// Экземпляр неизменяем после создания: поле overrides заполняется только в
// NewGenerator и дальше только читается. Это значит, что методы Generator
// потокобезопасны без блокировок.
//
// Использование:
//
//	gen := naming.NewGenerator(extraOverrides) // extraOverrides может быть nil
//	nodeCode := gen.NodeCode(street, house)
//
// Стандартный случай (без дополнительных сокращений) — пользуйтесь
// пакетной функцией MakeNodeCode: она работает через готовый defaultGen.
type Generator struct {
	overrides map[string]string
}

// NewGenerator создаёт генератор, объединяя встроенный baseNameOverrides
// с переданными дополнительными сокращениями.
//
// Приоритет: extraOverrides > baseNameOverrides. Если ключ есть в обоих —
// побеждает extraOverrides (override по определению).
//
// Ключи и значения в extraOverrides нормализуются: обрезаются пробелы по
// краям, приводится к нижнему регистру. Пустые ключи/значения пропускаются
// (защита от случайного мусора в файле).
//
// extraOverrides может быть nil — тогда генератор ведёт себя как defaultGen.
func NewGenerator(extraOverrides map[string]string) *Generator {
	merged := make(map[string]string, len(baseNameOverrides)+len(extraOverrides))
	for k, v := range baseNameOverrides {
		merged[k] = v
	}
	for k, v := range extraOverrides {
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.ToLower(strings.TrimSpace(v))
		if key == "" || val == "" {
			continue
		}
		merged[key] = val
	}
	return &Generator{overrides: merged}
}

// defaultGen — готовый экземпляр со встроенными правилами.
//
// Не мутируется после инициализации пакета; используется пакетной функцией
// MakeNodeCode для обратной совместимости.
var defaultGen = NewGenerator(nil)

// MakeNodeCode формирует код узла по встроенным правилам.
//
// Эквивалент (&Generator{overrides: baseNameOverrides}).NodeCode(street, house)
// или, что предпочтительнее для изоляции, NewGenerator(nil).NodeCode(...).
//
// Для передачи дополнительных сокращений используйте NewGenerator(extra)
// и метод NodeCode на полученном экземпляре.
func MakeNodeCode(street, house string) string {
	return defaultGen.NodeCode(street, house)
}

// NodeCode формирует код узла: <база><суффикс_улицы><дом>.
//
// Алгоритм:
//  1. Из street выделяется «база» (без слов "ул"/"улица" и без слова-типа
//     улицы из streetTypeSuffixes) и суффикс типа улицы.
//  2. База ищется в overrides (сначала extra, потом встроенные — но в
//     merged-карте уже объединено, так что просто overrides[baseName]).
//  3. Если не найдено — авто-генерация: первая буква + согласные, до 4
//     символов.
//  4. К суффиксу и дому транслитом (Transliterate) приклеивается результат.
//
// Примеры (при стандартных правилах):
//
//	"Болдина", "29"          -> "bldn29"     (авто)
//	"Ханинский проезд", "6"  -> "hanpr6"     (override "ханинский"=han + suffix "pr")
//	"проспект Ленина", "15"  -> "lenpt15"    (override "ленина"=len + suffix "pt")
//	"Кауля", "20б"           -> "kaul20b"
//
// Если street и house пусты — возвращает "" (используется для ЦОД-узлов
// без привязки к адресу, см. BuildHostname).
//
// ВНИМАНИЕ: для очень коротких названий (например, "Я") авто-код может
// получиться < 3 символов. BuildHostname отбраковывает такие имена с явной
// ошибкой — ответственность за длину nodeCode лежит на нём.
func (g *Generator) NodeCode(street, house string) string {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(street)))
	var baseWords []string
	var suffix string

	for _, w := range words {
		cleanW := strings.Trim(w, ".,")
		if cleanW == "ул" || cleanW == "улица" {
			continue
		}
		if suf, isType := streetTypeSuffixes[cleanW]; isType {
			suffix = suf
			continue
		}
		baseWords = append(baseWords, cleanW)
	}

	baseName := strings.Join(baseWords, " ")
	latHouse := Transliterate(house)

	// 1. Словарь (уже объединён в NewGenerator).
	if prefix, ok := g.overrides[baseName]; ok {
		return prefix + suffix + latHouse
	}

	// 2. Автоматическая генерация.
	latBase := Transliterate(baseName)
	if latBase == "" {
		return suffix + latHouse
	}

	var code strings.Builder
	code.WriteByte(latBase[0])

	vowels := "aeiouy"
	for i := 1; i < len(latBase) && code.Len() < 4; i++ {
		ch := latBase[i]
		if !strings.ContainsRune(vowels, rune(ch)) && unicode.IsLetter(rune(ch)) {
			code.WriteByte(ch)
		}
	}

	return code.String() + suffix + latHouse
}
