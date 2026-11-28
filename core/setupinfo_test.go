package core

import "testing"

// данные установленного сервера для мастера: имя без «(устройство)», порты из профиля, свой домен, CDN
func TestSetupInfo(t *testing.T) {
	p := &Profile{Name: "Германия (pc)", Server: "203.0.113.10", RDPUser: "cloud",
		SSH:  &SSHParams{User: "cloud", Port: 2222},
		AWG:  &AWGParams{Conf: "[Interface]\nPrivateKey = __LOCAL__\n[Peer]\nEndpoint = 203.0.113.10:51820\n"},
		Xray: &XrayParams{SNI: "site.example.com", WSHost: "vpn.example.com"}}
	si := setupInfo(p)
	want := SetupInfo{Host: "203.0.113.10", Port: 2222, Name: "Германия", Desktop: true, AWGPort: 51820,
		Domain: "vpn.example.com", RealityDomain: "site.example.com"}
	if si != want {
		t.Fatalf("получено %+v, ждали %+v", si, want)
	}
	// маскировка по умолчанию — не свой домен; без SSH — порт 22; без рабочего стола
	si = setupInfo(&Profile{Name: "Офис", Server: "198.51.100.5", Xray: &XrayParams{SNI: "www.samsung.com"}})
	if si.RealityDomain != "" || si.Port != 22 || si.Desktop || si.AWGPort != 443 || si.Name != "Офис" {
		t.Fatalf("по умолчанию: %+v", si)
	}
}

// доустановка: ключи берутся из профиля — открытые должны совпасть с теми, что сервер уже знает
func TestReuseDeviceKeys(t *testing.T) {
	priv, pub := newAWGKey()
	conf := "[Interface]\nPrivateKey = " + priv + "\nAddress = 10.77.0.5/24\n"
	if awgPriv(conf) != priv || awgPub(conf) != pub {
		t.Fatal("ключ AWG из профиля не совпал")
	}
	if awgPriv("[Interface]\nPrivateKey = __LOCAL__\n") != "" {
		t.Fatal("заглушка __LOCAL__ не ключ")
	}
	sp, spub, err := newSSHKey()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sshPubOf(sp); err != nil || got != spub {
		t.Fatalf("ключ SSH: %q / %v", got, err)
	}
}
