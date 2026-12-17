package naming

import (
	"strings"
	"testing"
)

func TestMakeNodeCode(t *testing.T) {
	tests := []struct {
		name   string
		street string
		house  string
		want   string
	}{
		{"авто", "Болдина", "147", "bldn147"},
		{"авто: ул. отбрасывается", "ул. Болдина", "147", "bldn147"},
		{"override + суффикс: шоссе", "Калужское шоссе", "1", "klsh1"},
		{"override + суффикс: проезд", "Ханинский проезд", "6", "hanpr6"},
		{"override + суффикс: проспект", "проспект Ленина", "15", "lenpt15"},
		{"override без суффикса: улица", "улица Ленина", "15", "len15"},
		{"override + дом с буквой", "Кауля", "100б", "kaul100b"},
		{"авто + суффикс: набережная", "Набережная реки", "5", "rknb5"},
		{"авто + суффикс: площадь", "Площадь Победы", "1", "pbdpl1"},
		{"короткое имя", "Я", "6", "y6"},
		{"оба пусты (ЦОД)", "", "", ""},
		{"нормализация: регистр + пробелы", "  БОЛДИНА  ", " 147 ", "bldn147"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MakeNodeCode(tc.street, tc.house); got != tc.want {
				t.Errorf("MakeNodeCode(%q, %q) = %q; ожидалось %q",
					tc.street, tc.house, got, tc.want)
			}
		})
	}
}

// TestMakeNodeCode_AllOverrides — синхронизация с baseNameOverrides.
func TestMakeNodeCode_AllOverrides(t *testing.T) {
	want := map[string]string{
		"кауля":          "kaul",
		"калужское":      "kl",
		"клары цеткина":  "ctkn",
		"ханинский":      "han",
		"новомосковская": "nmsk",
		"октябрьская":    "okt",
		"скуратовская":   "skur",
		"советская":      "sov",
		"хворостухина":   "hvor",
		"михеева":        "mhv",
		"металлургов":    "mtlg",
		"ликбеза":        "lkb",
		"менделеевская":  "mndl",
		"ленина":         "len",
	}
	for key, prefix := range baseNameOverrides {
		t.Run("словарь/"+key, func(t *testing.T) {
			exp, ok := want[key]
			if !ok {
				t.Errorf("ключ %q есть в baseNameOverrides, но не описан в тесте", key)
				return
			}
			if prefix != exp {
				t.Errorf("baseNameOverrides[%q] = %q, тест ожидает %q", key, prefix, exp)
			}
		})
	}
	for key := range want {
		t.Run("тест/"+key, func(t *testing.T) {
			if _, ok := baseNameOverrides[key]; !ok {
				t.Errorf("тест ожидает override для %q, но его нет в baseNameOverrides", key)
			}
		})
	}
}

// TestMakeNodeCode_AllSuffixes — синхронизация со streetTypeSuffixes.
// Итерирует map (а не захардкоженный список), чтобы ловить «добавил
// бульвар в словарь — забыл тест».
func TestMakeNodeCode_AllSuffixes(t *testing.T) {
	const base = "tstv" // авто-код для "Тестовая"
	for streetType, suffix := range streetTypeSuffixes {
		t.Run(streetType, func(t *testing.T) {
			got := MakeNodeCode("Тестовая "+streetType, "1")
			want := base + suffix + "1"
			if got != want {
				t.Errorf("MakeNodeCode(%q, \"1\") = %q; ожидалось %q",
					"Тестовая "+streetType, got, want)
			}
		})
	}
}

func TestMakeSiteSlug(t *testing.T) {
	tests := []struct {
		name   string
		street string
		house  string
		want   string
	}{
		{"простой", "Болдина", "147", "boldina-147"},
		{"тип улицы сохраняется", "Калужское шоссе", "2", "kaluzhskoe-shosse-2"},
		{"проспект сохраняется", "проспект Ленина", "15", "prospekt-lenina-15"},
		{"override НЕ применяется", "Кауля", "20", "kaulya-20"},
		{"оба пусты", "", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MakeSiteSlug(tc.street, tc.house); got != tc.want {
				t.Errorf("MakeSiteSlug(%q, %q) = %q; ожидалось %q",
					tc.street, tc.house, got, tc.want)
			}
		})
	}
}

func TestTransliterate(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"ё", "Ёж", "ezh"},
		{"щ", "Щука", "shchuka"},
		{"ъ", "Подъезд", "podezd"},
		{"ь", "Моль", "mol"},
		{"смешанное", "Болдина29", "boldina29"},
		{"разделитель выпадает", "ул. Ленина", "ullenina"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Transliterate(tc.in); got != tc.want {
				t.Errorf("Transliterate(%q) = %q; ожидалось %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestBuildHostname(t *testing.T) {
	tests := []struct {
		name   string
		region string
		node   string
		role   string
		index  int
		want   string
	}{
		{"обычное", "kal", "hanpr6", "agg", 1, "kal-hanpr-agg01"},
		{"номер 99", "kal", "bldn147", "agg", 99, "kal-bldn147-agg99"},
		{"ЦОД без node (bras)", "tul", "", "bras", 1, "tul-bras01"},
		{"ЦОД без node (br)", "kal", "", "br", 1, "kal-br01"},
		{"регистр нормализуется", "KAL", "HANPR20", "AGG", 1, "kal-hanpr20-agg01"},
		{"регион 4 буквы", "kalu", "bldn147", "agg", 1, "kalu-bldn147-agg01"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildHostname(tc.region, tc.node, tc.role, tc.index)
			if err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %q; ожидалось %q", got, tc.want)
			}
		})
	}
}

func TestBuildHostname_Errors(t *testing.T) {
	tests := []struct {
		name         string
		region       string
		node         string
		role         string
		index        int
		wantContains string
	}{
		{"пустой regionCode", "", "bldn147", "agg", 1, "regionCode is empty"},
		{"regionCode невалидный", "ka", "bldn147", "agg", 1, "regionCode"},
		{"пустой role", "kal", "bldn29", "", 1, "roleShortCode is empty"},
		{"role не из списка", "kal", "bldn147", "len", 1, "roleShortCode"},
		{"index=0", "kal", "bldn147", "agg", 0, "index=0"},
		{"index=100", "kal", "bldn147", "agg", 100, "index=100"},
		{"nodeCode короткий", "kal", "y6", "agg", 1, "nodeCode"},
		{"nodeCode длинный", "kal", "abcdefghijklm", "agg", 1, "nodeCode"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := BuildHostname(tc.region, tc.node, tc.role, tc.index)
			if err == nil {
				t.Fatal("ожидалась ошибка")
			}
			if !strings.Contains(err.Error(), tc.wantContains) {
				t.Errorf("сообщение %q не содержит %q", err.Error(), tc.wantContains)
			}
		})
	}
}

func TestValidateHostname(t *testing.T) {
	tests := []struct {
		name     string
		hostname string
		want     bool
	}{
		{"валидное", "kal-bldn147-agg01", true},
		{"валидное ЦОД", "kal-bras01", true},
		{"регион 4 буквы", "kal-bldn147-agg01", true},
		{"верхний регистр", "KAL-BLDN147-AGG01", false},
		{"номер 00", "kal-bldn147-agg00", false},
		{"неизвестная роль", "kal-bldn147-xyz01", false},
		{"нет номера", "kal-bldn147-agg", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidateHostname(tc.hostname); got != tc.want {
				t.Errorf("ValidateHostname(%q) = %v; ожидалось %v",
					tc.hostname, got, tc.want)
			}
		})
	}
}

func TestAllowedRoles_MatchRegex(t *testing.T) {
	for _, role := range allowedRoles {
		t.Run("роль/"+role, func(t *testing.T) {
			hn := "kal-bldn147-" + role + "01"
			if !ValidateHostname(hn) {
				t.Errorf("роль %q есть в allowedRoles, но hostname %q не матчится", role, hn)
			}
		})
	}
	if ValidateHostname("kal-bldn147-xyz01") {
		t.Error("неизвестная роль xyz прошла валидацию")
	}
}
