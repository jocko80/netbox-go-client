package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"netbox-client/internal/config"
	"netbox-client/internal/naming"
	"netbox-client/internal/netbox"
)

// DeviceRow — одна строка CSV.
//
// ВАЖНО: CSV — ИСТОЧНИК ИСТИНЫ для полей, которые импорт пишет в NetBox
// (site: name/slug/facility/region/address; device: name/custom_fields;
//
//	interface: mgmt0; ip: address/description/assignment).
//
// Ручные правки этих полей в NetBox будут перетёрты при следующем запуске.
//
// Порядок колонок в CSV НЕ фиксирован: парсер находит каждую колонку по
// имени из первой строки (см. mapHeaders). Это защищает от перестановки
// столбцов в Excel и позволяет добавлять произвольные лишние колонки
// (Примечание, Подъезд, Абонентов, ...) — они игнорируются.
type DeviceRow struct {
	CliHostname    string
	RegionSlug     string
	RegionPrefix   string
	Street         string
	House          string
	IP             string
	DeviceTypeSlug string
	RoleSlug       string
	PlatformSlug   string
	Protocol       string
}

// requiredColumns — обязательные колонки CSV.
//
// Порядок НЕ важен — все колонки ищутся по имени. Проверяется только
// наличие. Если какой-то нет — парсер сразу вернёт ошибку с указанием
// отсутствующих колонок (а не упадёт в цикле на невнятном
// "role %q не найден" или зальёт IP в поле street).
var requiredColumns = []string{
	"cli_hostname",
	"region_slug",
	"region_prefix",
	"street",
	"house",
	"ip",
	"device_type_slug",
	"role_slug",
	"platform_slug",
	"protocol",
}

// PreparedRow — строка CSV после валидации и вычисления имён. Формируется
// в первом проходе, чтобы падение одной строки не сдвигало нумерацию.
type PreparedRow struct {
	Row          DeviceRow
	LineNum      int
	NodeCode     string
	SiteSlug     string
	SiteName     string
	TargetName   string
	CIDR         string
	RoleID       int
	RoleCode     string
	DeviceTypeID int
	PlatformID   int
	RegionID     int
}

func main() {
	csvPath := flag.String("file", "data/core.csv",
		"Путь к CSV-файлу с устройствами (разделитель ';')")
	dryRun := flag.Bool("dry-run", false,
		"Режим проверки: показать имена и коды без записи в NetBox")
	defaultPrefix := flag.Int("default-prefix", 24,
		"Префикс CIDR по умолчанию, если в CSV IP без маски "+
			"(например, '10.0.0.5' -> '10.0.0.5/24')")
	overridesPath := flag.String("overrides", "",
		"Путь к файлу с дополнительными сокращениями улиц "+
			"(построчно 'улица=код', как .env). "+
			"Ключи — без типа улицы, в нижнем регистре; "+
			"перезаписывают встроенные baseNameOverrides.")
	flag.Parse()

	// Контекст, отменяемый по Ctrl+C / SIGTERM — чтобы прерывать долгие запросы.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// --- Загружаем дополнительные сокращения улиц (если флаг передан) ---
	var extraOverrides map[string]string
	if *overridesPath != "" {
		var err error
		extraOverrides, err = naming.LoadOverrides(*overridesPath)
		if err != nil {
			log.Fatalf("Ошибка загрузки overrides %s: %v", *overridesPath, err)
		}
		if len(extraOverrides) > 0 {
			log.Printf("загружено %d дополнительных сокращений улиц из %s",
				len(extraOverrides), *overridesPath)
		}
	}

	// Создаём генератор один раз — все имена считаются через него.
	// Если overridesPath не передан — extraOverrides == nil, и генератор
	// ведёт себя как defaultGen (встроенные правила из data.go).
	gen := naming.NewGenerator(extraOverrides)

	rows, err := readDevicesCSV(*csvPath)
	if err != nil {
		log.Fatalf("Ошибка чтения CSV %s: %v", *csvPath, err)
	}

	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("Ошибка конфигурации: %v", err)
	}

	client := netbox.NewClient(cfg.NetBoxURL, cfg.NetBoxToken,
		netbox.WithTimeout(30*time.Second),
		netbox.WithInsecureTLS(cfg.InsecureTLS),
	)

	// --- Загружаем справочники из NetBox ---
	allRoles, err := netbox.FetchAll[netbox.DeviceRoleResponse](ctx, client, "/api/dcim/device-roles/", nil)
	if err != nil {
		log.Fatalf("Ошибка загрузки ролей: %v", err)
	}
	roleIDBySlug := make(map[string]int, len(allRoles))
	roleCodeBySlug := make(map[string]string, len(allRoles))
	for _, r := range allRoles {
		roleIDBySlug[r.Slug] = r.ID
		if sc, ok := r.CustomFields["short_code"].(string); ok && sc != "" {
			roleCodeBySlug[r.Slug] = sc
		}
	}

	allPlatforms, err := netbox.FetchAll[netbox.PlatformResponse](ctx, client, "/api/dcim/platforms/", nil)
	if err != nil {
		log.Fatalf("Ошибка загрузки платформ: %v", err)
	}
	platIDBySlug := make(map[string]int, len(allPlatforms))
	for _, p := range allPlatforms {
		platIDBySlug[p.Slug] = p.ID
	}

	allDTs, err := netbox.FetchAll[netbox.DeviceTypeResponse](ctx, client, "/api/dcim/device-types/", nil)
	if err != nil {
		log.Fatalf("Ошибка загрузки Device Types: %v", err)
	}
	dtIDBySlug := make(map[string]int, len(allDTs))
	for _, dt := range allDTs {
		dtIDBySlug[dt.Slug] = dt.ID
	}

	allRegions, err := netbox.FetchAll[netbox.RegionResponse](ctx, client, "/api/dcim/regions/", nil)
	if err != nil {
		log.Fatalf("Ошибка загрузки регионов: %v", err)
	}
	regionIDBySlug := make(map[string]int, len(allRegions))
	for _, reg := range allRegions {
		regionIDBySlug[reg.Slug] = reg.ID
	}

	// --- Проход 1: валидация и предвычисление имён ---
	prepared, err := prepareRows(rows, *defaultPrefix, gen,
		roleIDBySlug, roleCodeBySlug, dtIDBySlug, platIDBySlug, regionIDBySlug)
	if err != nil {
		log.Fatalf("Ошибка подготовки данных: %v", err)
	}

	if *dryRun {
		fmt.Println("=== РЕЖИМ DRY-RUN (изменения в NetBox НЕ вносятся) ===")
		for _, p := range prepared {
			fmt.Printf("[DRY] %-20s | Site: %-22s (slug: %-22s, facility: %-8s) | IP: %-18s | CLI: %s\n",
				p.TargetName, p.SiteName, p.SiteSlug, p.NodeCode, p.CIDR, p.Row.CliHostname)
		}
		return
	}

	// --- Кастомные поля: должны существовать до первого POST устройства ---
	mustEnsureCF := func(name, label, typ string) {
		if _, _, err := client.EnsureCustomField(ctx, netbox.CustomFieldRequest{
			Name:        name,
			Label:       label,
			Type:        typ,
			ObjectTypes: []string{"dcim.device"},
		}); err != nil {
			log.Fatalf("EnsureCustomField %s: %v", name, err)
		}
	}
	mustEnsureCF("cli_hostname", "CLI Hostname", "text")
	mustEnsureCF("connection_protocol", "Connection Protocol", "text")

	// --- Проход 2: применение ---
	var failures []string
	siteCache := make(map[string]*netbox.SiteResponse, len(prepared))

	for _, p := range prepared {
		if err := processRow(ctx, client, p, siteCache); err != nil {
			msg := fmt.Sprintf("строка %d (%s): %v", p.LineNum, p.TargetName, err)
			failures = append(failures, msg)
			fmt.Fprintf(os.Stderr, "❌ %s\n", msg)
			continue
		}
	}

	if len(failures) > 0 {
		fmt.Fprintf(os.Stderr, "\n=== Импорт завершён с %d ошибками из %d строк ===\n",
			len(failures), len(prepared))
		for _, f := range failures {
			fmt.Fprintf(os.Stderr, "  - %s\n", f)
		}
		os.Exit(1)
	}
	fmt.Printf("\n=== Импорт успешно завершён: %d устройств ===\n", len(prepared))
}

// prepareRows валидирует CSV и предвычисляет имена. Не делает HTTP-запросов.
//
// Нумерация в именах (seqNum) зависит только от позиции строки в CSV и
// стабильна между запусками — падение одной строки на этапе применения
// не сдвигает номера следующих.
//
// gen — генератор с опциональными дополнительными сокращениями улиц
// (см. --overrides). Может быть создан через naming.NewGenerator(nil) для
// стандартного поведения.
func prepareRows(
	rows []DeviceRow,
	defaultPrefix int,
	gen *naming.Generator,
	roleIDBySlug map[string]int,
	roleCodeBySlug map[string]string,
	dtIDBySlug map[string]int,
	platIDBySlug map[string]int,
	regionIDBySlug map[string]int,
) ([]PreparedRow, error) {
	prepared := make([]PreparedRow, 0, len(rows))
	counters := make(map[string]int)

	for i, row := range rows {
		lineNum := i + 2 // +1 за header, +1 за 1-based

		roleID, ok := roleIDBySlug[row.RoleSlug]
		if !ok {
			return nil, fmt.Errorf("строка %d: роль %q не найдена в NetBox",
				lineNum, row.RoleSlug)
		}
		roleCode := roleCodeBySlug[row.RoleSlug]
		if roleCode == "" {
			return nil, fmt.Errorf(
				"строка %d: у роли %q не заполнен custom field short_code",
				lineNum, row.RoleSlug)
		}

		dtID, ok := dtIDBySlug[row.DeviceTypeSlug]
		if !ok {
			return nil, fmt.Errorf(
				"строка %d: шаблон DeviceType %q не найден в NetBox",
				lineNum, row.DeviceTypeSlug)
		}

		platID, ok := platIDBySlug[row.PlatformSlug]
		if !ok {
			return nil, fmt.Errorf(
				"строка %d: платформа %q не найдена в NetBox",
				lineNum, row.PlatformSlug)
		}

		regID, ok := regionIDBySlug[row.RegionSlug]
		if !ok {
			return nil, fmt.Errorf(
				"строка %d: регион %q не найден в NetBox",
				lineNum, row.RegionSlug)
		}

		if row.RegionPrefix == "" {
			return nil, fmt.Errorf("строка %d: пустой region_prefix", lineNum)
		}

		cidr, err := normalizeCIDR(row.IP, defaultPrefix)
		if err != nil {
			return nil, fmt.Errorf("строка %d: %w", lineNum, err)
		}

		nodeCode := gen.NodeCode(row.Street, row.House)
		siteSlug := naming.MakeSiteSlug(row.Street, row.House)
		siteName := fmt.Sprintf("%s, %s", row.Street, row.House)

		counterKey := fmt.Sprintf("%s:%s:%s", row.RegionPrefix, nodeCode, roleCode)
		counters[counterKey]++
		seqNum := counters[counterKey]

		targetName, err := naming.BuildHostname(row.RegionPrefix, nodeCode, roleCode, seqNum)
		if err != nil {
			return nil, fmt.Errorf("строка %d: %w", lineNum, err)
		}

		prepared = append(prepared, PreparedRow{
			Row:          row,
			LineNum:      lineNum,
			NodeCode:     nodeCode,
			SiteSlug:     siteSlug,
			SiteName:     siteName,
			TargetName:   targetName,
			CIDR:         cidr,
			RoleID:       roleID,
			RoleCode:     roleCode,
			DeviceTypeID: dtID,
			PlatformID:   platID,
			RegionID:     regID,
		})
	}

	return prepared, nil
}

// processRow применяет одну строку в NetBox. siteCache позволяет не дёргать
// EnsureSite повторно для одной и той же площадки.
func processRow(
	ctx context.Context,
	client *netbox.Client,
	p PreparedRow,
	siteCache map[string]*netbox.SiteResponse,
) error {
	site, ok := siteCache[p.SiteSlug]
	if !ok {
		var err error
		site, _, err = client.EnsureSite(ctx, netbox.SiteRequest{
			Name:            p.SiteName,
			Slug:            p.SiteSlug,
			Facility:        p.NodeCode,
			Region:          &p.RegionID,
			Status:          "active",
			PhysicalAddress: fmt.Sprintf("%s, д. %s", p.Row.Street, p.Row.House),
		})
		if err != nil {
			return fmt.Errorf("EnsureSite %s: %w", p.SiteSlug, err)
		}
		siteCache[p.SiteSlug] = site
	}

	dev, created, err := client.EnsureDevice(ctx, netbox.DeviceRequest{
		Name:       p.TargetName,
		DeviceType: p.DeviceTypeID,
		Role:       p.RoleID,
		Site:       site.ID,
		Platform:   &p.PlatformID,
		Status:     "active",
		CustomFields: map[string]any{
			"cli_hostname":            p.Row.CliHostname,
			"connection_protocol": p.Row.Protocol,
		},
	})
	if err != nil {
		return fmt.Errorf("EnsureDevice: %w", err)
	}

	iface, err := client.EnsureMgmtInterface(ctx, dev.ID, "mgmt0")
	if err != nil {
		return fmt.Errorf("EnsureMgmtInterface: %w", err)
	}

	ipObj, _, err := client.EnsureIPAddress(ctx, p.CIDR, iface.ID,
		fmt.Sprintf("Management %s (%s)", p.TargetName, p.Row.CliHostname))
	if err != nil {
		return fmt.Errorf("EnsureIPAddress %s: %w", p.CIDR, err)
	}

	// Primary IPv4 патчим только если реально отличается — экономим PATCH.
	if dev.PrimaryIP4 == nil || dev.PrimaryIP4.ID != ipObj.ID {
		if err := client.SetDevicePrimaryIP4(ctx, dev.ID, ipObj.ID); err != nil {
			return fmt.Errorf("SetDevicePrimaryIP4: %w", err)
		}
	}

	mark := "EXISTS "
	if created {
		mark = "CREATED"
	}
	fmt.Printf("[%s] %-20s (cli: %-10s) -> Site: %-20s | IP: %s\n",
		mark, dev.Name, p.Row.CliHostname, site.Name, p.CIDR)
	return nil
}

// normalizeCIDR:
//   - "10.0.0.5"       -> "10.0.0.5/<defaultPrefix>"
//   - "10.0.0.5/24"    -> "10.0.0.5/24"   (host bits сохраняются как вводил пользователь)
//   - "10.0.0.5/24/24" -> ошибка
func normalizeCIDR(raw string, defaultPrefix int) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("пустой IP")
	}

	if strings.Contains(raw, "/") {
		ip, ipnet, err := net.ParseCIDR(raw)
		if err != nil {
			return "", fmt.Errorf("некорректный CIDR %q: %w", raw, err)
		}
		ones, _ := ipnet.Mask.Size()
		return fmt.Sprintf("%s/%d", ip.String(), ones), nil
	}

	ip := net.ParseIP(raw)
	if ip == nil {
		return "", fmt.Errorf("некорректный IP %q", raw)
	}
	if defaultPrefix < 0 || defaultPrefix > 32 {
		return "", fmt.Errorf("некорректный -default-prefix=/%d", defaultPrefix)
	}
	return fmt.Sprintf("%s/%d", ip.String(), defaultPrefix), nil
}

// mapHeaders строит индекс колонок по имени из первой строки CSV.
//
// Правила:
//   - Порядок колонок не важен: каждая ищется по имени.
//   - Лишние колонки (Примечание, Подъезд, Абонентов, ...) — молча
//     игнорируются.
//   - Все обязательные колонки (required) должны присутствовать; если
//     какой-то нет — возвращается ошибка со списком отсутствующих.
//   - Пустые заголовки пропускаются (Excel оставляет такие после случайного
//     редактирования).
//   - Дубликаты имён — ошибка (почти всегда признак ручной ошибки).
//   - UTF-8 BOM (\ufeff), который Excel добавляет перед первым заголовком
//     при сохранении в «CSV UTF-8», снимается. Без этого header[0] был бы
//     "\ufeffcli_hostname" и не совпал бы с "cli_hostname".
func mapHeaders(header []string, required []string) (map[string]int, error) {
	idx := make(map[string]int, len(header))
	for i, h := range header {
		clean := strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))
		if clean == "" {
			continue
		}
		if prev, dup := idx[clean]; dup {
			return nil, fmt.Errorf(
				"дублирующийся заголовок колонки %q (индексы %d и %d)",
				clean, prev, i)
		}
		idx[clean] = i
	}

	var missing []string
	for _, req := range required {
		if _, ok := idx[req]; !ok {
			missing = append(missing, req)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf(
			"в CSV отсутствуют обязательные колонки: %s\n  ожидается: %s",
			strings.Join(missing, ", "),
			strings.Join(required, ", "),
		)
	}

	return idx, nil
}

// readDevicesCSV читает CSV: заголовок → индекс колонок по именам → строки.
//
// Порядок колонок не важен (см. mapHeaders). Пустые строки и строки-комментарии
// (начинающиеся с '#') пропускаются csv.Reader'ом.
func readDevicesCSV(path string) ([]DeviceRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.Comma = ';'
	r.Comment = '#'
	r.TrimLeadingSpace = true

	header, err := r.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("файл пуст (нет заголовка)")
	}
	if err != nil {
		return nil, fmt.Errorf("чтение заголовка: %w", err)
	}

	colIdx, err := mapHeaders(header, requiredColumns)
	if err != nil {
		return nil, err
	}

	// get достаёт значение по имени колонки. Индекс гарантированно есть
	// (проверено в mapHeaders). Проверка `i >= len(rec)` — страховка на
	// случай, если csv.Reader настроят иначе (FieldsPerRecord=-1); при
	// дефолтных настройках csv.Reader сам отдаст ошибку "wrong number of
	// fields" ещё на r.Read().
	get := func(rec []string, name string) string {
		i := colIdx[name]
		if i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}

	var result []DeviceRow
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			if pe, ok := err.(*csv.ParseError); ok {
				return nil, fmt.Errorf("строка %d, колонка %d: %w",
					pe.Line, pe.Column, pe.Err)
			}
			return nil, err
		}
		result = append(result, DeviceRow{
			CliHostname:    get(rec, "cli_hostname"),
			RegionSlug:     get(rec, "region_slug"),
			RegionPrefix:   get(rec, "region_prefix"),
			Street:         get(rec, "street"),
			House:          get(rec, "house"),
			IP:             get(rec, "ip"),
			DeviceTypeSlug: get(rec, "device_type_slug"),
			RoleSlug:       get(rec, "role_slug"),
			PlatformSlug:   get(rec, "platform_slug"),
			Protocol:       get(rec, "protocol"),
		})
	}

	if len(result) == 0 {
		log.Printf("предупреждение: в CSV %s нет ни одной строки данных", path)
	}
	return result, nil
}
