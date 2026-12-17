package netbox

// PaginatedResponse — стандартная обёртка списков в NetBox API.
type PaginatedResponse[T any] struct {
	Count   int     `json:"count"`
	Next    *string `json:"next"`
	Results []T     `json:"results"`
}

// ChoiceField — формат полей выбора в ответах NetBox API.
type ChoiceField struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// NestedRef — краткая ссылка на связанный объект в ответах API.
type NestedRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

// --- Extras: Custom Fields ---

type CustomFieldRequest struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	ObjectTypes []string `json:"object_types"`
	GroupName   string   `json:"group_name,omitempty"`
	Description string   `json:"description,omitempty"`
}

type CustomFieldResponse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// --- DCIM: Regions ---

type RegionRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description,omitempty"`
}

type RegionResponse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// --- DCIM: Sites ---

type SiteRequest struct {
	Name            string         `json:"name"`
	Slug            string         `json:"slug"`
	Facility        string         `json:"facility,omitempty"`
	Region          *int           `json:"region,omitempty"`
	Status          string         `json:"status,omitempty"`
	PhysicalAddress string         `json:"physical_address,omitempty"`
	Description     string         `json:"description,omitempty"`
	CustomFields    map[string]any `json:"custom_fields,omitempty"`
}

type SiteResponse struct {
	ID              int            `json:"id"`
	Name            string         `json:"name"`
	Slug            string         `json:"slug"`
	Facility        string         `json:"facility"`
	Status          ChoiceField    `json:"status"`
	PhysicalAddress string         `json:"physical_address"`
	CustomFields    map[string]any `json:"custom_fields"`
}

// --- DCIM: Device Roles & Platforms & Device Types ---

type DeviceRoleRequest struct {
	Name         string         `json:"name"`
	Slug         string         `json:"slug"`
	Color        string         `json:"color"`
	Description  string         `json:"description,omitempty"`
	CustomFields map[string]any `json:"custom_fields,omitempty"`
}

type DeviceRoleResponse struct {
	ID           int            `json:"id"`
	Name         string         `json:"name"`
	Slug         string         `json:"slug"`
	CustomFields map[string]any `json:"custom_fields"`
}

type PlatformRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type PlatformResponse struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type DeviceTypeResponse struct {
	ID           int       `json:"id"`
	Manufacturer NestedRef `json:"manufacturer"`
	Model        string    `json:"model"`
	Slug         string    `json:"slug"`
}

// --- DCIM: Devices & Interfaces ---

type DeviceRequest struct {
	Name         string         `json:"name"`
	DeviceType   int            `json:"device_type"`
	Role         int            `json:"role"`
	Site         int            `json:"site"`
	Platform     *int           `json:"platform,omitempty"`
	Status       string         `json:"status"`
	PrimaryIP4   *int           `json:"primary_ip4,omitempty"`
	Comments     string         `json:"comments,omitempty"`
	CustomFields map[string]any `json:"custom_fields,omitempty"`
}

type DeviceResponse struct {
	ID           int                `json:"id"`
	Name         string             `json:"name"`
	DeviceType   DeviceTypeResponse `json:"device_type"`
	Role         NestedRef          `json:"role"`
	Site         NestedRef          `json:"site"`
	Status       ChoiceField        `json:"status"`
	PrimaryIP4   *NestedRef         `json:"primary_ip4"`
	CustomFields map[string]any     `json:"custom_fields"`
}

type InterfaceRequest struct {
	Device   int    `json:"device"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	MgmtOnly bool   `json:"mgmt_only"`
}

type InterfaceResponse struct {
	ID     int       `json:"id"`
	Device NestedRef `json:"device"`
	Name   string    `json:"name"`
}

// --- IPAM: IP Addresses ---

type IPAddressRequest struct {
	Address            string `json:"address"` // формат CIDR, например "172.23.193.117/24"
	Status             string `json:"status"`
	AssignedObjectType string `json:"assigned_object_type,omitempty"` // "dcim.interface"
	AssignedObjectID   *int   `json:"assigned_object_id,omitempty"`
	Description        string `json:"description,omitempty"`
}

type IPAddressResponse struct {
	ID                 int         `json:"id"`
	Address            string      `json:"address"`
	Status             ChoiceField `json:"status"`
	AssignedObjectType string      `json:"assigned_object_type"`
	AssignedObjectID   *int        `json:"assigned_object_id"`
	Description        string      `json:"description"`
}
