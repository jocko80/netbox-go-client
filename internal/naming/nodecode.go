// Package naming реализует Стандарт именования сетевых устройств v2.2.
//
// Формат hostname:
//
//	<город:3-4>-<код_узла:3-12>-<роль><номер:2>
//	<город:3-4>-<роль><номер:2>                    (ЦОД-узел без привязки к адресу)
//
// Примеры:
//
//	kal-bldn55-len01   — устройство на ул. Болдина, 29, роль «Ленинградская», №1
//	kal-hanpr55-agg12   — устройство на Ханинском проезде, 6, роль agg, №12
//	kal-bras01         — Bras в ЦОД «XXX» (без привязки к адресу)
//
// Данные (словари, роли, regexp) — в data.go.
// Генератор с пользовательскими исключениями — в generator.go.
// Парсер --overrides-файла — в overrides.go.
package naming

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Transliterate переводит кириллицу в латиницу, оставляя только буквы и цифры.
//
// НЕ-буквы и НЕ-цифры (пробелы, дефисы, точки, запятые, слэши) МОЛЧА
// ВЫБРАСЫВАЮТСЯ. "проспект-ленина" -> "prospektlenina".
// На входе ожидаются строки, разделённые пробелами.
func Transliterate(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if val, ok := translitMap[r]; ok {
			b.WriteString(val)
		} else if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// MakeSiteSlug формирует читаемый slug для URL площадки.
//
// Slug СОХРАНЯЕТ тип улицы (в отличие от NodeCode, где тип свёрнут в суффикс):
//
//	"Болдина", "55"              -> "boldina-55"
//	"Калужское шоссе", "55"       -> "kaluzhskoe-shosse-55"
//	"ул. Ленина", "15"           -> "lenina-15"
func MakeSiteSlug(street, house string) string {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(street)))
	var slugParts []string
	for _, w := range words {
		cleanW := strings.Trim(w, ".,")
		if cleanW == "ул" || cleanW == "улица" {
			continue
		}
		if t := Transliterate(cleanW); t != "" {
			slugParts = append(slugParts, t)
		}
	}
	if h := Transliterate(house); h != "" {
		slugParts = append(slugParts, h)
	}
	return strings.Join(slugParts, "-")
}

// BuildHostname собирает и валидирует имя устройства.
//
// Формат:
//
//	<город>-<код_узла>-<роль><NN>     если nodeCode != ""
//	<город>-<роль><NN>                если nodeCode == ""  (ЦОД-узел)
//
// Все параметры нормализуются (TrimSpace + ToLower). При нарушении контракта
// возвращается явная ошибка с указанием виновного параметра.
//
// Порядок: явные проверки (пустые, диапазон, формат) → сборка →
// ValidateHostname как последний рубеж.
func BuildHostname(regionCode, nodeCode, roleShortCode string, index int) (string, error) {
	lcReg := strings.ToLower(strings.TrimSpace(regionCode))
	lcRole := strings.ToLower(strings.TrimSpace(roleShortCode))
	lcNode := strings.ToLower(strings.TrimSpace(nodeCode))

	if lcReg == "" {
		return "", errors.New("BuildHostname: regionCode is empty")
	}
	if !regionCodeRegex.MatchString(lcReg) {
		return "", fmt.Errorf(
			"BuildHostname: regionCode %q должен быть 3-4 [a-z]", lcReg)
	}

	if lcRole == "" {
		return "", errors.New("BuildHostname: roleShortCode is empty")
	}
	if !slices.Contains(allowedRoles, lcRole) {
		return "", fmt.Errorf(
			"BuildHostname: roleShortCode %q не из списка разрешённых ролей {%s}",
			lcRole, strings.Join(allowedRoles, ", "))
	}

	if index < 1 || index > 99 {
		return "", fmt.Errorf(
			"BuildHostname: index=%d вне диапазона 01..99", index)
	}

	if lcNode != "" && (len(lcNode) < 3 || len(lcNode) > 12) {
		return "", fmt.Errorf(
			"BuildHostname: nodeCode %q должен быть 3-12 символов [a-z0-9] (получено %d)",
			lcNode, len(lcNode))
	}

	var name string
	if lcNode == "" {
		name = fmt.Sprintf("%s-%s%02d", lcReg, lcRole, index)
	} else {
		name = fmt.Sprintf("%s-%s-%s%02d", lcReg, lcNode, lcRole, index)
	}

	if !ValidateHostname(name) {
		return "", fmt.Errorf(
			"hostname %q не соответствует Стандарту v2.2 "+
				"(region=%q node=%q role=%q index=%d)",
			name, lcReg, lcNode, lcRole, index)
	}
	return name, nil
}

// ValidateHostname проверяет соответствие имени устройства Стандарту v2.2.
// Ожидает УЖЕ нормализованное (lowercase) имя.
func ValidateHostname(hostname string) bool {
	return hostnameRegex.MatchString(hostname)
}
