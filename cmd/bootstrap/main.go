package main

import (
	"context"
	"fmt"
	"log"

	"netbox-client/internal/config"
	"netbox-client/internal/netbox"
)

func main() {
	// 1. Загружаем конфигурацию из .env
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("Errors configuration: %v", err)
	}

	client := netbox.NewClient(cfg.NetBoxURL, cfg.NetBoxToken, netbox.WithInsecureTLS(cfg.InsecureTLS))
	ctx := context.Background()

	// 2. Создаём Custom Fields
	customFields := []netbox.CustomFieldRequest{
		{
			Name:        "short_code",
			Label:       "Short Code",
			Type:        "text",
			ObjectTypes: []string{"dcim.devicerole"},
			GroupName:   "Naming Standard",
			Description: "Короткий код роли для генерации hostname (csw, agg, asw и др.)",
		},
		{
			Name:        "node_code",
			Label:       "Node Code",
			Type:        "text",
			ObjectTypes: []string{"dcim.site"},
			GroupName:   "Naming Standard",
			Description: "Короткий код узла связи (например: bldn29, kaul20b)",
		},
		{
			Name:        "cli_hostname",
			Label:       "Cli Hostname",
			Type:        "text",
			ObjectTypes: []string{"dcim.device"},
			GroupName:   "Migration & Automation",
			Description: "Hostname на устройстве",
		},
		{
			Name:        "connection_protocol",
			Label:       "Connection Protocol",
			Type:        "text",
			ObjectTypes: []string{"dcim.device"},
			GroupName:   "Migration & Automation",
			Description: "Протокол управления для Nornir/Ansible (ssh, telnet, netconf)",
		},
	}

	fmt.Println("=== Validate Custom Fields ===")
	for _, cf := range customFields {
		_, created, err := client.EnsureCustomField(ctx, cf)
		if err != nil {
			log.Fatalf("Error CustomFields %s: %v", cf.Name, err)
		}
		if created {
			fmt.Printf("[CREATED] CustomFields '%s'\n", cf.Name)
		} else {
			fmt.Printf("[EXISTS] CustomFields '%s'\n", cf.Name)
		}
	}

	// 3. Создаём ваши роли устройств (Device Roles)
	roles := []netbox.DeviceRoleRequest{
		{Name: "Core Switch", Slug: "core-switch", Color: "aa1409", Description: "Транзитное ядро (кольцо ERPS/OSPF)", CustomFields: map[string]any{"short_code": "csw"}},
		{Name: "Aggregation Switch", Slug: "aggregation-switch", Color: "f44336", Description: "Агрегация доступа, клиентские VLAN", CustomFields: map[string]any{"short_code": "agg"}},
		{Name: "Access Switch", Slug: "access-switch", Color: "2196f3", Description: "Коммутатор доступа (подключение абонентов)", CustomFields: map[string]any{"short_code": "asw"}},
		{Name: "Core Router", Slug: "core-router", Color: "9c27b0", Description: "Маршрутизатор ядра", CustomFields: map[string]any{"short_code": "cr"}},
		{Name: "Border Router", Slug: "border-router", Color: "673ab7", Description: "BGP, пиринг, обмен с другими AS", CustomFields: map[string]any{"short_code": "br"}},
		{Name: "BRAS / BNG", Slug: "bras", Color: "3f51b5", Description: "Терминация абонентов (PPPoE, IPoE, RADIUS, QoS)", CustomFields: map[string]any{"short_code": "bras"}},
		{Name: "Virtual Chassis", Slug: "virtual-chassis", Color: "ff5722", Description: "Стек коммутаторов (логическое устройство)", CustomFields: map[string]any{"short_code": "vc"}},
		{Name: "Firewall", Slug: "firewall", Color: "e91e63", Description: "Межсетевой экран", CustomFields: map[string]any{"short_code": "fw"}},
		{Name: "Access Point", Slug: "access-point", Color: "00bcd4", Description: "Точка доступа Wi-Fi", CustomFields: map[string]any{"short_code": "ap"}},
		{Name: "Hot-Spot", Slug: "hot-spot", Color: "009688", Description: "Wi-Fi точка доступа / контроллер", CustomFields: map[string]any{"short_code": "hs"}},
		{Name: "Radio Relay", Slug: "radio-relay", Color: "4caf50", Description: "Радиорелейная станция (P2P/P2MP)", CustomFields: map[string]any{"short_code": "rr"}},
		{Name: "Voice Gateway", Slug: "voice-gateway", Color: "8bc34a", Description: "VoIP-шлюз, SIP-транк", CustomFields: map[string]any{"short_code": "vgw"}},
		{Name: "PBX", Slug: "pbx", Color: "cddc39", Description: "АТС (телефония)", CustomFields: map[string]any{"short_code": "pbx"}},
		{Name: "IPTV", Slug: "iptv", Color: "ffeb3b", Description: "IPTV-серверы, DVB, QAM", CustomFields: map[string]any{"short_code": "tv"}},
		{Name: "SDH", Slug: "sdh", Color: "ffc107", Description: "SDH мультиплексор (STM)", CustomFields: map[string]any{"short_code": "sdh"}},
		{Name: "Management", Slug: "management", Color: "607d8b", Description: "Out-of-band управление устройствами", CustomFields: map[string]any{"short_code": "mgmt"}},
	}

	fmt.Println("\n=== Validate Device Roles ===")
	for _, r := range roles {
		role, created, err := client.EnsureDeviceRole(ctx, r)
		if err != nil {
			log.Fatalf("Error Role %s: %v", r.Slug, err)
		}
		if created {
			fmt.Printf("[CREATED] Role '%s' (ID=%d, code=%v)\n", role.Name, role.ID, r.CustomFields["short_code"])
		} else {
			fmt.Printf("[EXISTS]  Role '%s' (ID=%d)\n", role.Name, role.ID)
		}
	}

	// 4. Создаём базовые платформы (Platforms) для Nornir / Ansible
	platforms := []netbox.PlatformRequest{
		{Name: "Juniper JunOS", Slug: "junos"},
		{Name: "Cisco IOS", Slug: "ios"},
		{Name: "Eltex MES", Slug: "eltex_mes"},
		{Name: "MikroTik RouterOS", Slug: "routeros"},
	}

	fmt.Println("\n=== Validate Platforms ===")
	for _, p := range platforms {
		plat, created, err := client.EnsurePlatform(ctx, p)
		if err != nil {
			log.Fatalf("Error Platform %s: %v", p.Slug, err)
		}
		if created {
			fmt.Printf("[CREATED] Platform '%s' (slug=%s, ID=%d)\n", plat.Name, plat.Slug, plat.ID)
		} else {
			fmt.Printf("[EXISTS]  Platform '%s' (slug=%s, ID=%d)\n", plat.Name, plat.Slug, plat.ID)
		}
	}

	fmt.Println("\nИнициализация справочников успешно завершена!")
}
