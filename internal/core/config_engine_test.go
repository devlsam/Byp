package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xtls/xray-core/infra/conf"
)

func TestParseAndValidateMultiProtocols(t *testing.T) {
	mgr := NewXrayManager()

	// 1. VLESS + XHTTP + REALITY + pqv + VLESS Encryption (preserve encryption!)
	vlessLink := "vless://11111111-1111-1111-1111-111111111111@example.com:443?type=xhttp&mode=packet-up&path=%2Fmyxhttp&host=cdn.example.com&security=reality&sni=www.google.com&fp=chrome&pbk=testPublicKey12345678901234567890123456789&sid=aabbcc&spx=%2F&encryption=mlkem768x25519plus.native.0rtt.testkey#XHTTP-Test"
	profs, err := mgr.ParseShareLinks(vlessLink)
	if err != nil {
		t.Fatalf("ParseShareLinks VLESS failed: %v", err)
	}
	if len(profs) != 1 {
		t.Fatalf("expected 1 profile, got %d", len(profs))
	}
	if profs[0].Protocol != "vless" || profs[0].Server != "example.com" || profs[0].Port != 443 || profs[0].RawLink != vlessLink {
		t.Fatalf("unexpected VLESS metadata: %+v", profs[0])
	}
	var ob map[string]any
	if err := json.Unmarshal([]byte(profs[0].OutboundJSON), &ob); err != nil {
		t.Fatalf("unmarshal VLESS outbound failed: %v", err)
	}
	settings := ob["settings"].(map[string]any)
	if enc, _ := settings["encryption"].(string); !strings.HasPrefix(enc, "mlkem768") {
		t.Fatalf("expected VLESS encryption preserved, got %v", settings["encryption"])
	}

	// 2. Hysteria2 with salamander + port hopping + brutal
	hy2Link := "hysteria2://my-secret-auth@hy2.example.com:8443,20000-20010?obfs=salamander&obfs-password=obfs1234&sni=hy2.example.com&up=50%20mbps&down=100%20mbps&hop-interval=25#HY2-Node"
	hyProfs, err := mgr.ParseShareLinks(hy2Link)
	if err != nil {
		t.Fatalf("ParseShareLinks Hysteria2 failed: %v", err)
	}
	if len(hyProfs) != 1 || hyProfs[0].Protocol != "hysteria" || hyProfs[0].Server != "hy2.example.com" {
		t.Fatalf("unexpected Hysteria2 profile: %+v", hyProfs)
	}
	if res := ValidateConfigJSON(hyProfs[0].OutboundJSON); !res.Valid {
		t.Fatalf("Hysteria2 failed Xray validation: %s", res.Error)
	}
	if exported, err := ExportProfileToShareLink(hyProfs[0].OutboundJSON, hyProfs[0].Name); err != nil || !strings.HasPrefix(exported, "hysteria2://") {
		t.Fatalf("Hysteria2 export failed: link=%q err=%v", exported, err)
	}

	// 3. WireGuard INI .conf
	wgINI := `
[Interface]
PrivateKey = YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE=
Address = 172.16.0.2/32
MTU = 1280

[Peer]
PublicKey = YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI=
Endpoint = engage.cloudflareclient.com:2408
PersistentKeepalive = 25
`
	wgProfs, err := mgr.ParseShareLinks(wgINI)
	if err != nil {
		t.Fatalf("ParseShareLinks WireGuard INI failed: %v", err)
	}
	if len(wgProfs) != 1 || wgProfs[0].Protocol != "wireguard" || wgProfs[0].Server != "engage.cloudflareclient.com" || wgProfs[0].Port != 2408 {
		t.Fatalf("unexpected WireGuard profile: %+v", wgProfs)
	}
	if res := ValidateConfigJSON(wgProfs[0].OutboundJSON); !res.Valid {
		t.Fatalf("WireGuard failed Xray validation: %s", res.Error)
	}
	wgLink, err := ExportProfileToShareLink(wgProfs[0].OutboundJSON, "WARP-WG")
	if err != nil || !strings.HasPrefix(wgLink, "wg://") {
		t.Fatalf("WireGuard export failed: %q err=%v", wgLink, err)
	}
	wgProfs2, err := mgr.ParseShareLinks(wgLink)
	if err != nil || len(wgProfs2) != 1 || wgProfs2[0].Server != "engage.cloudflareclient.com" {
		t.Fatalf("WireGuard round-trip failed: %+v err=%v", wgProfs2, err)
	}

	// 4. HTTP & SOCKS5 links
	multiLinks := "socks5://user1:pass1@1.2.3.4:1080#SocksNode\nhttp://u2:p2@5.6.7.8:8080#HttpNode"
	proxyProfs, err := mgr.ParseShareLinks(multiLinks)
	if err != nil || len(proxyProfs) != 2 {
		t.Fatalf("expected 2 profiles (socks+http), got %d err=%v", len(proxyProfs), err)
	}
	for _, p := range proxyProfs {
		if p.RawLink == "" {
			t.Fatalf("expected RawLink preserved in multi-line parse for %s", p.Name)
		}
		if res := ValidateConfigJSON(p.OutboundJSON); !res.Valid {
			t.Fatalf("%s failed Xray validation: %s", p.Protocol, res.Error)
		}
	}
}

func TestFullChainedJSONImportAndMerge(t *testing.T) {
	mgr := NewXrayManager()
	fullXrayJSON := `{
	  "outbounds": [
	    {
	      "tag": "my-vless",
	      "protocol": "vless",
	      "settings": {
	        "address": "server.example.com",
	        "port": 443,
	        "id": "11111111-1111-1111-1111-111111111111",
	        "encryption": "none"
	      },
	      "streamSettings": {
	        "network": "ws",
	        "security": "tls",
	        "tlsSettings": {
	          "serverName": "server.example.com",
	          "allowInsecure": true
	        },
	        "sockopt": {
	          "dialerProxy": "frag-out"
	        }
	      }
	    },
	    {
	      "tag": "frag-out",
	      "protocol": "freedom",
	      "settings": {
	        "fragment": {
	          "packets": "tlshello",
	          "length": "50-100",
	          "interval": "10-20"
	        }
	      }
	    },
	    {
	      "tag": "direct",
	      "protocol": "freedom",
	      "settings": {}
	    },
	    {
	      "tag": "block",
	      "protocol": "blackhole",
	      "settings": {}
	    }
	  ]
	}`

	profs, err := mgr.ParseShareLinks(fullXrayJSON)
	if err != nil {
		t.Fatalf("ParseShareLinks full JSON failed: %v", err)
	}
	if len(profs) != 1 {
		t.Fatalf("expected full chained JSON to stay 1 profile (not split utility outbounds), got %d", len(profs))
	}
	if profs[0].Protocol != "vless" || profs[0].Server != "server.example.com" {
		t.Fatalf("unexpected primary metadata: %+v", profs[0])
	}

	// Merge with BindIP & an external chain hop, verify allowInsecure stripped, no duplicate direct/block, sendThrough only on tail
	hopOb, err := BuildOutboundFromParams(CustomOutboundParams{
		Protocol: "socks",
		Name:     "RelayHop",
		Server:   "9.9.9.9",
		Port:     1080,
	})
	if err != nil {
		t.Fatalf("BuildOutboundFromParams socks failed: %v", err)
	}

	mergedStr, err := MergeCompleteConfig(profs[0].OutboundJSON, ConfigMergerOptions{
		BindIP:         "192.168.1.10",
		ServerDomain:   "server.example.com",
		ServerIP:       "1.2.3.4",
		ChainOutbounds: []map[string]any{hopOb},
	})
	if err != nil {
		t.Fatalf("MergeCompleteConfig failed: %v", err)
	}

	if res := ValidateConfigJSON(mergedStr); !res.Valid {
		t.Fatalf("merged full config rejected by Xray-core: %s\nJSON:\n%s", res.Error, mergedStr)
	}

	var merged map[string]any
	_ = json.Unmarshal([]byte(mergedStr), &merged)
	obs := merged["outbounds"].([]any)

	directCount := 0
	for _, rawOb := range obs {
		m := rawOb.(map[string]any)
		if m["tag"] == "direct" {
			directCount++
		}
		if m["tag"] == "proxy" {
			if _, hasSendThrough := m["sendThrough"]; hasSendThrough {
				t.Fatalf("proxy outbound with dialerProxy should NOT have sendThrough bound")
			}
		}
		if m["tag"] == "frag-out" {
			if st, _ := m["sendThrough"].(string); st != "192.168.1.10" {
				t.Fatalf("expected frag-out egress to have sendThrough=192.168.1.10, got %v", m["sendThrough"])
			}
		}
	}
	if directCount != 1 {
		t.Fatalf("expected exactly 1 direct outbound (no duplicate), got %d", directCount)
	}
}

func TestBuilderAllProtocolsAndFinalMaskValidation(t *testing.T) {
	cases := []CustomOutboundParams{
		{
			Protocol:      "vless",
			Name:          "xhttp-tls",
			Server:        "edge.example.com",
			Port:          443,
			UUID:          "11111111-1111-1111-1111-111111111111",
			Network:       "xhttp",
			XhttpMode:     "packet-up",
			Path:          "/api",
			HostHeader:    "edge.example.com",
			Security:      "tls",
			ALPN:          "h2,http/1.1",
			FinalMaskJSON: `{"tcp":[{"type":"fragment","settings":{"packets":"tlshello","length":"100-200","delay":"10-20"}}]}`,
		},
		{
			Protocol:        "hysteria",
			Name:            "hy2-built",
			Server:          "hy.example.com",
			Port:            8443,
			Password:        "secret",
			Hy2ObfsPassword: "obfspassword1",
			Hy2Ports:        "20000-20010",
			Hy2HopInterval:  20,
			Hy2UpMbps:       "50 mbps",
			Hy2DownMbps:     "100 mbps",
		},
		{
			Protocol:    "wireguard",
			Name:        "wg-built",
			Server:      "162.159.192.1",
			Port:        2408,
			WgSecretKey: "YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE=",
			WgPublicKey: "YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI=",
			WgAddress:   "172.16.0.2/32",
			WgMTU:       1280,
		},
		{
			Protocol:        "masque",
			Name:            "masque-built",
			Server:          "162.159.198.1",
			Port:            443,
			MasqueRemoteDNS: "1.1.1.1,8.8.8.8",
			ServerName:      "consumer-masque.cloudflareclient.com",
		},
	}

	for _, tc := range cases {
		ob, err := BuildOutboundFromParams(tc)
		if err != nil {
			t.Fatalf("BuildOutboundFromParams(%s) failed: %v", tc.Name, err)
		}
		b, _ := json.Marshal(ob)
		if res := ValidateConfigJSON(string(b)); !res.Valid {
			t.Fatalf("ValidateConfigJSON(%s) failed: %s\nJSON: %s", tc.Name, res.Error, string(b))
		}
	}

	// Verify invalid JSON is caught cleanly
	badRes := ValidateConfigJSON(`{"protocol":"vless","settings":{"address":"example.com","port":0}}`)
	if badRes.Valid {
		t.Fatalf("expected invalid config to fail ValidateConfigJSON")
	}
}

func TestMeasureOutboundsBatchLocalServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	mgr := NewXrayManager()
	targets := []PingTarget{
		{
			ID:           "freedom-local",
			OutboundJSON: `{"protocol":"freedom","tag":"direct-probe","settings":{}}`,
		},
		{
			ID:           "invalid-outbound",
			OutboundJSON: `{"protocol":"vless","settings":{"address":"127.0.0.1","port":0}}`,
		},
	}

	results := mgr.MeasureOutboundsBatch(targets, srv.URL, 3*time.Second, nil)
	if results["freedom-local"] <= 0 {
		t.Fatalf("expected positive real HTTP delay through freedom Xray outbound, got %d", results["freedom-local"])
	}
	if results["invalid-outbound"] != -1 {
		t.Fatalf("expected -1 for invalid outbound, got %d", results["invalid-outbound"])
	}
}

func TestUnencryptedVLESSValidateMergeAndPingPrep(t *testing.T) {
	noTLSvless := `{
	  "protocol": "vless",
	  "tag": "Test",
	  "settings": {
	    "address": "fb.viptoptechnology.shop",
	    "port": 15036,
	    "id": "ec1167e0-952f-4d98-aaaa-bbbbbbbbbbbb",
	    "encryption": "none"
	  },
	  "streamSettings": {
	    "network": "raw",
	    "security": "none"
	  }
	}`

	res := ValidateConfigJSON(noTLSvless)
	if !res.Valid {
		t.Fatalf("expected unencrypted VLESS to pass ValidateConfigJSON via no-TLS bridge, got: %s", res.Error)
	}
	if !strings.Contains(res.Summary, "no-TLS bridged") {
		t.Fatalf("expected summary to mention no-TLS bridged, got %q", res.Summary)
	}

	// Also verify chained/fragmented unencrypted VLESS works in MergeCompleteConfig and builds cleanly via conf.Config
	hopOb, _ := BuildOutboundFromParams(CustomOutboundParams{
		Protocol: "freedom",
		Name:     "frag",
	})
	mergedStr, err := MergeCompleteConfig(noTLSvless, ConfigMergerOptions{
		BindIP:         "192.168.1.5",
		ServerDomain:   "fb.viptoptechnology.shop",
		ServerIP:       "1.2.3.4",
		ChainOutbounds: []map[string]any{hopOb},
	})
	if err != nil {
		t.Fatalf("MergeCompleteConfig failed for unencrypted VLESS: %v", err)
	}

	var cfg conf.Config
	if err := json.Unmarshal([]byte(mergedStr), &cfg); err != nil {
		t.Fatalf("unmarshal merged config failed: %v", err)
	}
	if _, err := cfg.Build(); err != nil {
		t.Fatalf("conf.Config.Build() failed on merged unencrypted VLESS: %v\nJSON:\n%s", err, mergedStr)
	}

	var mergedDoc map[string]any
	_ = json.Unmarshal([]byte(mergedStr), &mergedDoc)
	dnsMap := mergedDoc["dns"].(map[string]any)
	hosts := dnsMap["hosts"].(map[string]any)
	if hosts["proxynode"] != "1.2.3.4" {
		t.Fatalf("expected dns.hosts.proxynode to resolve directly to 1.2.3.4, got %v", hosts["proxynode"])
	}

	// Verify ping preparation succeeds for no-TLS VLESS without rejecting it
	dnsHosts := make(map[string]any)
	detours, entryTag, err := preparePingTargetOutbounds(PingTarget{
		ID:           "no-tls-test",
		OutboundJSON: noTLSvless,
	}, 0, dnsHosts)
	if err != nil || len(detours) == 0 || entryTag == "" || dnsHosts["proxynode-0-0"] == nil {
		t.Fatalf("preparePingTargetOutbounds failed for unencrypted VLESS: err=%v detours=%d hosts=%v", err, len(detours), dnsHosts)
	}
}
