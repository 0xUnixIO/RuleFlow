package api

import (
	"testing"

	"github.com/ablate-ai/RuleFlow/database"
)

func TestBuildManualNodeFromRequestKeepsExistingNameOnReimport(t *testing.T) {
	h := &Handlers{}
	existing := &database.Node{
		ID:       1,
		Name:     "旧名称",
		Protocol: "ss",
		Server:   "old.example.com",
		Port:     1234,
		Config: map[string]interface{}{
			"cipher":   "aes-256-gcm",
			"password": "old",
		},
		Enabled: true,
		Tags:    []string{"keep"},
	}

	node, err := h.buildManualNodeFromRequest(manualNodeRequest{
		Name:     existing.Name,
		Protocol: "share",
		ShareURL: "ss://YWVzLTI1Ni1nY206OGI4Z3pnWkpVdXQ3NEtMV0k4ckNtSkpYS2hiNkplN1dqaHgxM0Eyc0tQOD0@72.234.229.126:38280?type=tcp#telegram%40wenwencc-f3lpezxl",
		Tags:     []string{"keep"},
		Enabled:  true,
	}, existing)
	if err != nil {
		t.Fatalf("buildManualNodeFromRequest() error = %v", err)
	}

	if node.Name != existing.Name {
		t.Fatalf("重新导入时名称被覆盖: got %q want %q", node.Name, existing.Name)
	}
	if node.Server != "72.234.229.126" {
		t.Fatalf("Server = %q, want %q", node.Server, "72.234.229.126")
	}
	if node.Port != 38280 {
		t.Fatalf("Port = %d, want %d", node.Port, 38280)
	}
}

func TestBuildManualNodeFromRequestTailscale(t *testing.T) {
	h := &Handlers{}

	node, err := h.buildManualNodeFromRequest(manualNodeRequest{
		Name:     " 🏠 tailscale-home ",
		Protocol: "tailscale",
		Server:   "ignored.example.com",
		Port:     1,
		Config: map[string]interface{}{
			"auth-key":    "tskey-auth-example",
			"control-url": "https://hs.example.com:8443",
		},
		Enabled: true,
	}, nil)
	if err != nil {
		t.Fatalf("buildManualNodeFromRequest() error = %v", err)
	}
	if node.Name != "🏠 tailscale-home" || node.Protocol != "tailscale" {
		t.Fatalf("name/protocol = %q/%q", node.Name, node.Protocol)
	}
	if node.Server != "hs.example.com" || node.Port != 8443 {
		t.Fatalf("server/port 应取自 control-url，got %s:%d", node.Server, node.Port)
	}

	node, err = h.buildManualNodeFromRequest(manualNodeRequest{Name: "ts", Protocol: "tailscale", Enabled: true}, nil)
	if err != nil {
		t.Fatalf("空配置应走交互式登录，不应报错: %v", err)
	}
	if node.Server != "controlplane.tailscale.com" || node.Port != 443 || node.Config == nil {
		t.Fatalf("默认控制服务器不符合预期: %s:%d config=%v", node.Server, node.Port, node.Config)
	}

	if _, err := h.buildManualNodeFromRequest(manualNodeRequest{
		Name: "ts", Protocol: "tailscale",
		Config: map[string]interface{}{"auth-key": "k", "interactive-login": true},
	}, nil); err == nil {
		t.Fatalf("auth-key 与 interactive-login 同时设置应报错")
	}
}
