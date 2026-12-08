//go:build !windows

package core

// Сквозная проверка доустановки уже установленного сервера (кнопка «Подставить»): устройство с профилем без канала
// SSH проверяет сервер ещё раз — сервер узнаёт его (новый «владелец» не появляется), профиль обновляется на месте
// и получает канал SSH. Сервер должен быть уже установлен мастером (с рабочим столом).
//   MOST_SETUP_HOST=<адрес> MOST_SETUP_USER=ubuntu MOST_SETUP_KEY=<файл закрытого ключа>
//   go test -run TestSetupRerun -v -timeout 240m ./core/

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func runSetup(t *testing.T, req SetupReq) *Setup {
	t.Helper()
	info, err := inspect(req)
	if err != nil {
		t.Fatal("обследование:", err)
	}
	req.HostKey, _ = info["fingerprint"].(string)
	s := &Setup{}
	if err := s.Start(req); err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); ; time.Sleep(10 * time.Second) {
		st := s.state()
		if e, _ := st["error"].(string); e != "" {
			t.Fatalf("установка остановилась: %s", e)
		}
		if d, _ := st["done"].(bool); d {
			t.Logf("проверка сервера закончена за %s", time.Since(start).Round(time.Second))
			return s
		}
		if time.Since(start) > 100*time.Minute {
			t.Fatal("не закончилась за 100 минут")
		}
	}
}

func TestSetupRerun(t *testing.T) {
	host := os.Getenv("MOST_SETUP_HOST")
	if host == "" {
		t.Skip("MOST_SETUP_HOST не задан")
	}
	key, err := os.ReadFile(os.Getenv("MOST_SETUP_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	SetDataDir(t.TempDir())
	base := SetupReq{Host: host, User: os.Getenv("MOST_SETUP_USER"), Key: string(key), Name: "Проверка доустановки",
		Desktop: true, AWGPort: 443, Chrome: os.Getenv("MOST_SETUP_APPS") == "1",
		ChatGPT: os.Getenv("MOST_SETUP_APPS") == "1", Perplexity: os.Getenv("MOST_SETUP_APPS") == "1"}

	// 1. «старое» устройство: профиль владельца без канала SSH (как у серверов, поставленных до 0.9.23)
	s1 := runSetup(t, base)
	pj, err := s1.profileJSON()
	if err != nil {
		t.Fatal(err)
	}
	p1, err := importProfile(pj)
	if err != nil {
		t.Fatal(err)
	}
	p1.SSH = nil
	id := profileID(p1)
	if err := writeProfile(id, p1); err != nil {
		t.Fatal(err)
	}
	chs := buildChannels(p1)
	var before []map[string]any
	if err := adminCall(chs, "GET", "/api/devices", p1.AdminToken, nil, &before); err != nil {
		t.Fatal("устройства:", err)
	}
	for _, c := range chs {
		c.Close()
	}
	t.Logf("устройств на сервере до доустановки: %d, каналов в профиле: %d", len(before), len(buildChannels(p1)))

	// 2. доустановка с этого же устройства, как после «Подставить»
	req := base
	req.ProfileID = id
	s2 := runSetup(t, req)
	if s2.updateTarget() != id {
		t.Fatalf("мастер не узнал профиль: %q", s2.updateTarget())
	}
	pj2, _ := s2.profileJSON()
	p2, err := replaceProfile(id, pj2)
	if err != nil {
		t.Fatal(err)
	}
	if awgPriv(p2.AWG.Conf) != awgPriv(p1.AWG.Conf) {
		t.Error("ключ AWG устройства сменился — сервер заведёт нового «владельца»")
	}
	if p2.SSH == nil {
		t.Fatal("после доустановки у профиля нет канала SSH")
	}
	files, _ := filepath.Glob(filepath.Join(profilesDir(), "*.bin"))
	if len(files) != 1 {
		t.Errorf("профилей стало %d — рядом появился второй", len(files))
	}
	chs = buildChannels(p2)
	defer func() {
		for _, c := range chs {
			c.Close()
		}
	}()
	for _, c := range chs {
		if d, err := probe(c); err != nil && c.ID() == "cdn" {
			t.Logf("канал cdn: %v (на стенде домен CDN не ведёт на машину — не ошибка доустановки)", err)
		} else if err != nil {
			t.Errorf("канал %s: %v", c.ID(), err)
		} else {
			t.Logf("канал %s: RDP отвечает, %s", c.ID(), d.Round(time.Millisecond))
		}
	}
	var after []map[string]any
	if err := adminCall(chs, "GET", "/api/devices", p2.AdminToken, nil, &after); err == nil && len(after) != len(before) {
		t.Errorf("устройств было %d, стало %d — доустановка завела новое", len(before), len(after))
	}
	t.Logf("каналов в профиле после доустановки: %d", len(chs))
	// убрать проверочное устройство
	_ = adminCall(chs, "DELETE", "/api/devices?pub="+url.QueryEscape(awgPub(p2.AWG.Conf)), p2.AdminToken, nil, &map[string]any{})
}
