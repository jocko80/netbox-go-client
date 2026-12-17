package netbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// normalizeCIDR приводит IP/CIDR к канонической форме, которую использует NetBox.
//   - "10.0.0.5"    -> "10.0.0.5/32"   (IPv4) / "10.0.0.5/128" (IPv6)
//   - "10.0.0.5/24" -> "10.0.0.5/24"   (host bits сохраняются — NetBox хранит IP с host bits)
//   - "10.0.0.5/24/24" -> ошибка
func normalizeCIDR(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("empty CIDR")
	}
	if !strings.Contains(s, "/") {
		ip := net.ParseIP(s)
		if ip == nil {
			return "", fmt.Errorf("invalid IP %q", s)
		}
		if ip.To4() != nil {
			return s + "/32", nil
		}
		return s + "/128", nil
	}
	ip, ipnet, err := net.ParseCIDR(s)
	if err != nil {
		return "", fmt.Errorf("invalid CIDR %q: %w", s, err)
	}
	ones, _ := ipnet.Mask.Size()
	return fmt.Sprintf("%s/%d", ip.String(), ones), nil
}

// EnsureCustomField проверяет наличие кастомного поля и создаёт при отсутствии.
func (c *Client) EnsureCustomField(ctx context.Context, cf CustomFieldRequest) (*CustomFieldResponse, bool, error) {
	if cf.Name == "" {
		return nil, false, errors.New("EnsureCustomField: Name is required")
	}

	getCF := func() (*CustomFieldResponse, error) {
		raw, err := c.doRequest(ctx, http.MethodGet, "/api/extras/custom-fields/", url.Values{"name": {cf.Name}}, nil)
		if err != nil {
			return nil, err
		}
		var parsed PaginatedResponse[CustomFieldResponse]
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		if parsed.Count > 0 {
			return &parsed.Results[0], nil
		}
		return nil, nil
	}

	existing, err := getCF()
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		return existing, false, nil
	}

	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/extras/custom-fields/", nil, cf)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getCF(); getErr == nil && retryExisting != nil {
				return retryExisting, false, nil
			}
		}
		return nil, false, err
	}

	var created CustomFieldResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, false, err
	}
	return &created, true, nil
}

// EnsureDeviceRole ищет роль по slug или name; для существующей обновляет
// custom_fields через PATCH и возвращает актуальный объект.
func (c *Client) EnsureDeviceRole(ctx context.Context, role DeviceRoleRequest) (*DeviceRoleResponse, bool, error) {
	if role.Slug == "" && role.Name == "" {
		return nil, false, errors.New("EnsureDeviceRole: Slug or Name is required")
	}

	getRole := func() (*DeviceRoleResponse, error) {
		if role.Slug != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/device-roles/", url.Values{"slug": {role.Slug}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[DeviceRoleResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		if role.Name != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/device-roles/", url.Values{"name": {role.Name}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[DeviceRoleResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		return nil, nil
	}

	existing, err := getRole()
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		if len(role.CustomFields) > 0 {
			patch := map[string]any{"custom_fields": role.CustomFields}
			endpoint := fmt.Sprintf("/api/dcim/device-roles/%d/", existing.ID)
			patchedRaw, err := c.doRequest(ctx, http.MethodPatch, endpoint, nil, patch)
			if err != nil {
				return nil, false, fmt.Errorf("patch device role %s: %w", existing.Slug, err)
			}
			if err := json.Unmarshal(patchedRaw, existing); err != nil {
				return nil, false, fmt.Errorf("unmarshal patched device role: %w", err)
			}
		}
		return existing, false, nil
	}

	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/dcim/device-roles/", nil, role)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getRole(); getErr == nil && retryExisting != nil {
				return retryExisting, false, nil
			}
		}
		return nil, false, err
	}

	var created DeviceRoleResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, false, err
	}
	return &created, true, nil
}

// EnsurePlatform ищет платформу по slug или name и создаёт при отсутствии.
func (c *Client) EnsurePlatform(ctx context.Context, p PlatformRequest) (*PlatformResponse, bool, error) {
	if p.Slug == "" && p.Name == "" {
		return nil, false, errors.New("EnsurePlatform: Slug or Name is required")
	}

	getPlat := func() (*PlatformResponse, error) {
		if p.Slug != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/platforms/", url.Values{"slug": {p.Slug}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[PlatformResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		if p.Name != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/platforms/", url.Values{"name": {p.Name}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[PlatformResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		return nil, nil
	}

	existing, err := getPlat()
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		return existing, false, nil
	}

	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/dcim/platforms/", nil, p)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getPlat(); getErr == nil && retryExisting != nil {
				return retryExisting, false, nil
			}
		}
		return nil, false, err
	}

	var created PlatformResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, false, err
	}
	return &created, true, nil
}

// EnsureRegion ищет регион по slug (с fallback по name) и создаёт при отсутствии.
func (c *Client) EnsureRegion(ctx context.Context, reg RegionRequest) (*RegionResponse, bool, error) {
	if reg.Slug == "" && reg.Name == "" {
		return nil, false, errors.New("EnsureRegion: Slug or Name is required")
	}

	getRegion := func() (*RegionResponse, error) {
		if reg.Slug != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/regions/", url.Values{"slug": {reg.Slug}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[RegionResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		if reg.Name != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/regions/", url.Values{"name": {reg.Name}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[RegionResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		return nil, nil
	}

	existing, err := getRegion()
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		return existing, false, nil
	}

	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/dcim/regions/", nil, reg)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getRegion(); getErr == nil && retryExisting != nil {
				return retryExisting, false, nil
			}
		}
		return nil, false, err
	}

	var created RegionResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, false, err
	}
	return &created, true, nil
}

// EnsureSite ищет площадку по slug или name; для существующей патчит только
// непустые и реально изменённые поля (без потери данных).
func (c *Client) EnsureSite(ctx context.Context, site SiteRequest) (*SiteResponse, bool, error) {
	if site.Slug == "" && site.Name == "" {
		return nil, false, errors.New("EnsureSite: Slug or Name is required")
	}

	getSite := func() (*SiteResponse, error) {
		if site.Slug != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/sites/", url.Values{"slug": {site.Slug}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[SiteResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		if site.Name != "" {
			raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/sites/", url.Values{"name": {site.Name}}, nil)
			if err != nil {
				return nil, err
			}
			var parsed PaginatedResponse[SiteResponse]
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return nil, err
			}
			if parsed.Count > 0 {
				return &parsed.Results[0], nil
			}
		}
		return nil, nil
	}

	existing, err := getSite()
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		patch := make(map[string]any)
		if site.Name != "" && site.Name != existing.Name {
			patch["name"] = site.Name
		}
		if site.Facility != "" && site.Facility != existing.Facility {
			patch["facility"] = site.Facility
		}
		if site.PhysicalAddress != "" && site.PhysicalAddress != existing.PhysicalAddress {
			patch["physical_address"] = site.PhysicalAddress
		}
		if site.Region != nil {
			patch["region"] = *site.Region
		}

		if len(patch) > 0 {
			endpoint := fmt.Sprintf("/api/dcim/sites/%d/", existing.ID)
			patchedRaw, err := c.doRequest(ctx, http.MethodPatch, endpoint, nil, patch)
			if err != nil {
				return nil, false, fmt.Errorf("patch site %s: %w", existing.Slug, err)
			}
			if err := json.Unmarshal(patchedRaw, existing); err != nil {
				return nil, false, fmt.Errorf("unmarshal patched site: %w", err)
			}
		}
		return existing, false, nil
	}

	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/dcim/sites/", nil, site)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getSite(); getErr == nil && retryExisting != nil {
				return retryExisting, false, nil
			}
		}
		return nil, false, err
	}

	var created SiteResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, false, err
	}
	return &created, true, nil
}

// GetDeviceTypeBySlug находит шаблон оборудования по его slug.
func (c *Client) GetDeviceTypeBySlug(ctx context.Context, slug string) (*DeviceTypeResponse, error) {
	raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/device-types/", url.Values{"slug": {slug}}, nil)
	if err != nil {
		return nil, err
	}
	var parsed PaginatedResponse[DeviceTypeResponse]
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	if parsed.Count == 0 {
		return nil, fmt.Errorf("device type со slug '%s' не найден в NetBox (сначала импортируйте шаблон)", slug)
	}
	return &parsed.Results[0], nil
}

// EnsureDevice ищет устройство по (name, site_id) и создаёт при отсутствии.
//
// Для уже существующего устройства:
//   - custom_fields МЕРЖАТСЯ с существующими (значения из dev.CustomFields
//     перезаписывают одноимённые ключи, остальные ключи сохраняются);
//   - PATCH отправляется только если реально есть изменения;
//   - остальные поля (device_type, role, site, platform, status) не меняются —
//     это атрибуты создания, ручное вмешательство в них через импорт опасно.
//
// Site, DeviceType и Role обязательны: без них нельзя однозначно определить
// устройство (одинаковые имена допустимы в разных сайтах) и POST упадёт
// валидацией.
func (c *Client) EnsureDevice(ctx context.Context, dev DeviceRequest) (*DeviceResponse, bool, error) {
	if dev.Name == "" {
		return nil, false, errors.New("EnsureDevice: Name is required")
	}
	if dev.Site == 0 {
		return nil, false, errors.New("EnsureDevice: Site is required (числовой ID сайта)")
	}
	if dev.DeviceType == 0 {
		return nil, false, errors.New("EnsureDevice: DeviceType is required")
	}
	if dev.Role == 0 {
		return nil, false, errors.New("EnsureDevice: Role is required")
	}

	getDev := func() (*DeviceResponse, error) {
		q := url.Values{
			"name":    {dev.Name},
			"site_id": {fmt.Sprintf("%d", dev.Site)},
		}
		raw, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/devices/", q, nil)
		if err != nil {
			return nil, err
		}
		var parsed PaginatedResponse[DeviceResponse]
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		if parsed.Count > 0 {
			return &parsed.Results[0], nil
		}
		return nil, nil
	}

	existing, err := getDev()
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		if len(dev.CustomFields) > 0 {
			merged := make(map[string]any, len(existing.CustomFields)+len(dev.CustomFields))
			for k, v := range existing.CustomFields {
				merged[k] = v
			}
			for k, v := range dev.CustomFields {
				merged[k] = v
			}

			// Сравниваем через JSON — ключи map сортируются, детерминированно.
			existingJSON, _ := json.Marshal(existing.CustomFields)
			mergedJSON, _ := json.Marshal(merged)
			if string(existingJSON) != string(mergedJSON) {
				endpoint := fmt.Sprintf("/api/dcim/devices/%d/", existing.ID)
				patchedRaw, err := c.doRequest(ctx, http.MethodPatch, endpoint, nil,
					map[string]any{"custom_fields": merged})
				if err != nil {
					return nil, false, fmt.Errorf("patch device %s custom_fields: %w", existing.Name, err)
				}
				if err := json.Unmarshal(patchedRaw, existing); err != nil {
					return nil, false, fmt.Errorf("unmarshal patched device: %w", err)
				}
			}
		}
		return existing, false, nil
	}

	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/dcim/devices/", nil, dev)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getDev(); getErr == nil && retryExisting != nil {
				return retryExisting, false, nil
			}
		}
		return nil, false, err
	}

	var created DeviceResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, false, err
	}
	return &created, true, nil
}

// EnsureMgmtInterface находит или создаёт управляющий интерфейс на устройстве.
//
// Порядок поиска:
//  1. Интерфейс с точным именем ifaceName (то, что просил пользователь).
//  2. Любой интерфейс с mgmt_only=true на этом устройстве (защита от дубля,
//     если шаблон оборудования создал mgmt-интерфейс под другим именем —
//     например "Management0").
//  3. Если ничего не нашли — создаём новый с именем ifaceName и mgmt_only=true.
//
// Если найден интерфейс на шаге 2 с другим именем — возвращается он;
// вызывающий код увидит фактическое имя через InterfaceResponse.Name.
func (c *Client) EnsureMgmtInterface(ctx context.Context, deviceID int, ifaceName string) (*InterfaceResponse, error) {
	if deviceID <= 0 {
		return nil, errors.New("EnsureMgmtInterface: deviceID is required")
	}
	if ifaceName == "" {
		return nil, errors.New("EnsureMgmtInterface: ifaceName is required")
	}

	getIface := func() (*InterfaceResponse, error) {
		// 1. Точное имя
		qName := url.Values{
			"device_id": {fmt.Sprintf("%d", deviceID)},
			"name":      {ifaceName},
		}
		rawName, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/interfaces/", qName, nil)
		if err != nil {
			return nil, err
		}
		var parsedName PaginatedResponse[InterfaceResponse]
		if err := json.Unmarshal(rawName, &parsedName); err != nil {
			return nil, err
		}
		if parsedName.Count > 0 {
			return &parsedName.Results[0], nil
		}

		// 2. Любой mgmt_only
		qMgmt := url.Values{
			"device_id": {fmt.Sprintf("%d", deviceID)},
			"mgmt_only": {"true"},
		}
		rawMgmt, err := c.doRequest(ctx, http.MethodGet, "/api/dcim/interfaces/", qMgmt, nil)
		if err != nil {
			return nil, err
		}
		var parsedMgmt PaginatedResponse[InterfaceResponse]
		if err := json.Unmarshal(rawMgmt, &parsedMgmt); err != nil {
			return nil, err
		}
		if parsedMgmt.Count > 0 {
			return &parsedMgmt.Results[0], nil
		}
		return nil, nil
	}

	existing, err := getIface()
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	req := InterfaceRequest{
		Device:   deviceID,
		Name:     ifaceName,
		Type:     "virtual",
		MgmtOnly: true,
	}
	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/dcim/interfaces/", nil, req)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getIface(); getErr == nil && retryExisting != nil {
				return retryExisting, nil
			}
		}
		return nil, err
	}

	var created InterfaceResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// EnsureIPAddress создаёт IP-адрес или привязывает существующий IP к указанному
// интерфейсу.
//
// Поведение для существующего IP:
//   - не привязан ни к чему → PATCH assigned_object_type/id (+ description если задан)
//   - привязан к этому же интерфейсу → обновляет description если задан, иначе no-op
//   - привязан к ДРУГОМУ интерфейсу → ошибка (осознанно не переприсваиваем,
//     чтобы случайно не «увести» IP с продакшн-устройства)
//
// CIDR нормализуется (добавляется /32 или /128, если префикс не указан).
func (c *Client) EnsureIPAddress(ctx context.Context, cidr string, ifaceID int, description string) (*IPAddressResponse, bool, error) {
	if ifaceID <= 0 {
		return nil, false, errors.New("EnsureIPAddress: ifaceID is required")
	}

	normalized, err := normalizeCIDR(cidr)
	if err != nil {
		return nil, false, fmt.Errorf("EnsureIPAddress: %w", err)
	}

	getIP := func() (*IPAddressResponse, error) {
		raw, err := c.doRequest(ctx, http.MethodGet, "/api/ipam/ip-addresses/", url.Values{"address": {normalized}}, nil)
		if err != nil {
			return nil, err
		}
		var parsed PaginatedResponse[IPAddressResponse]
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, err
		}
		if parsed.Count == 0 {
			return nil, nil
		}
		return &parsed.Results[0], nil
	}

	existing, err := getIP()
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		// IP уже привязан к другому интерфейсу — не переприсваиваем.
		if existing.AssignedObjectID != nil && *existing.AssignedObjectID != ifaceID {
			return nil, false, fmt.Errorf(
				"ip %s is already assigned to %s/%d, refusing to reassign to interface %d",
				normalized, existing.AssignedObjectType, *existing.AssignedObjectID, ifaceID,
			)
		}

		patch := map[string]any{}
		if existing.AssignedObjectID == nil || *existing.AssignedObjectID != ifaceID {
			patch["assigned_object_type"] = "dcim.interface"
			patch["assigned_object_id"] = ifaceID
		}
		if description != "" && description != existing.Description {
			patch["description"] = description
		}

		if len(patch) > 0 {
			endpoint := fmt.Sprintf("/api/ipam/ip-addresses/%d/", existing.ID)
			patchedRaw, err := c.doRequest(ctx, http.MethodPatch, endpoint, nil, patch)
			if err != nil {
				return nil, false, fmt.Errorf("patch ip %s: %w", normalized, err)
			}
			if err := json.Unmarshal(patchedRaw, existing); err != nil {
				return nil, false, fmt.Errorf("unmarshal patched ip: %w", err)
			}
		}
		return existing, false, nil
	}

	req := IPAddressRequest{
		Address:            normalized,
		Status:             "active",
		AssignedObjectType: "dcim.interface",
		AssignedObjectID:   &ifaceID,
		Description:        description,
	}
	createdRaw, err := c.doRequest(ctx, http.MethodPost, "/api/ipam/ip-addresses/", nil, req)
	if err != nil {
		if isAlreadyExistsError(err) {
			if retryExisting, getErr := getIP(); getErr == nil && retryExisting != nil {
				return retryExisting, false, nil
			}
		}
		return nil, false, err
	}

	var created IPAddressResponse
	if err := json.Unmarshal(createdRaw, &created); err != nil {
		return nil, false, err
	}
	return &created, true, nil
}

// SetDevicePrimaryIP4 назначает Primary IPv4 для устройства через PATCH.
func (c *Client) SetDevicePrimaryIP4(ctx context.Context, deviceID, ipID int) error {
	if deviceID <= 0 || ipID <= 0 {
		return errors.New("SetDevicePrimaryIP4: deviceID and ipID must be positive")
	}
	patch := map[string]any{
		"primary_ip4": ipID,
	}
	endpoint := fmt.Sprintf("/api/dcim/devices/%d/", deviceID)
	_, err := c.doRequest(ctx, http.MethodPatch, endpoint, nil, patch)
	return err
}
