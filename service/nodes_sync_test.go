package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
)

func enableNodesSetting(t *testing.T, enabled bool) {
	t.Helper()
	val := "false"
	if enabled {
		val = "true"
	}
	s := &SettingService{}
	payload, _ := json.Marshal(map[string]string{"nodesEnabled": val})
	if err := s.Save(database.GetDB(), payload); err != nil {
		t.Fatalf("Save nodesEnabled: %v", err)
	}
	if err := s.LoadNodesEnabled(); err != nil {
		t.Fatalf("LoadNodesEnabled: %v", err)
	}
	t.Cleanup(func() {
		off, _ := json.Marshal(map[string]string{"nodesEnabled": "false"})
		_ = s.Save(database.GetDB(), off)
		_ = s.LoadNodesEnabled()
	})
}

type mockNodePanel struct {
	mu       sync.Mutex
	fail     bool
	inbounds []RemoteInbound
	clients  []model.Client
	nextID   uint
	saves    []string
	resets   [][]uint
}

func newMockNodePanel(initial []model.Client) *mockNodePanel {
	return &mockNodePanel{
		inbounds: []RemoteInbound{{Id: 1, Type: "vless", Tag: "vless-in", ListenPort: 443}},
		clients:  append([]model.Client(nil), initial...),
		nextID:   100,
	}
}

func (m *mockNodePanel) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.fail {
			http.Error(w, "node unavailable", http.StatusServiceUnavailable)
			return
		}
		_ = r.ParseForm()
		switch r.URL.Path {
		case "/apiv2/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"obj": map[string]any{
					"sys": map[string]any{"hostName": "mock-node", "appVersion": "1.6.8"},
					"sbd": map[string]any{"running": true},
				},
			})
		case "/apiv2/inbounds":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"obj":     map[string]any{"inbounds": m.inbounds},
			})
		case "/apiv2/nodeClients":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"obj":     map[string]any{"clients": m.clients},
			})
		case "/apiv2/save":
			act := r.FormValue("action")
			m.saves = append(m.saves, act)
			switch act {
			case "new":
				var payload struct {
					Name string `json:"name"`
				}
				_ = json.Unmarshal([]byte(r.FormValue("data")), &payload)
				c := model.Client{Id: m.nextID, Name: payload.Name, Enable: true}
				m.nextID++
				m.clients = append(m.clients, c)
			case "del":
				var id uint
				_ = json.Unmarshal([]byte(r.FormValue("data")), &id)
				kept := m.clients[:0]
				for _, c := range m.clients {
					if c.Id != id {
						kept = append(kept, c)
					}
				}
				m.clients = kept
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"obj":     map[string]any{"clients": m.clients},
			})
		case "/apiv2/resetNodeClientTraffic":
			var ids []uint
			_ = json.Unmarshal([]byte(r.FormValue("ids")), &ids)
			m.resets = append(m.resets, ids)
			target := make(map[uint]bool, len(ids))
			for _, id := range ids {
				target[id] = true
			}
			for i := range m.clients {
				if target[m.clients[i].Id] {
					m.clients[i].TotalUp += m.clients[i].Up
					m.clients[i].TotalDown += m.clients[i].Down
					m.clients[i].Up = 0
					m.clients[i].Down = 0
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			http.Error(w, "unknown endpoint", http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestNodeNeedsClientSync(t *testing.T) {
	localByID := map[uint]model.Client{1: {Id: 1, Name: "alice"}}
	remoteByID := map[uint]model.Client{10: {Id: 10, Name: "alice"}}
	healthy := []model.NodeClient{{NodeId: 1, ClientId: 1, RemoteClientId: 10}}

	if nodeNeedsClientSync(model.Node{}, healthy, remoteByID, localByID) {
		t.Fatal("healthy matching node unexpectedly flagged for sync")
	}
	if !nodeNeedsClientSync(model.Node{LastError: "timeout"}, healthy, remoteByID, localByID) {
		t.Fatal("node with LastError must trigger client reconciliation")
	}
	if !nodeNeedsClientSync(model.Node{}, nil, remoteByID, localByID) {
		t.Fatal("unmapped local client must trigger client sync")
	}
	orphaned := []model.NodeClient{{NodeId: 1, ClientId: 999, RemoteClientId: 10}}
	if !nodeNeedsClientSync(model.Node{}, orphaned, remoteByID, localByID) {
		t.Fatal("orphaned mapping must trigger client sync")
	}
	if !nodeNeedsClientSync(model.Node{}, healthy, map[uint]model.Client{}, localByID) {
		t.Fatal("missing remote client ID must trigger client sync")
	}
}

func TestRefreshRemoteUsageReconcilesRecoveredNodeErrors(t *testing.T) {
	nodesSettingTestDB(t)
	enableNodesSetting(t, true)
	db := database.GetDB()

	alice := model.Client{Name: "alice", Enable: true, Inbounds: json.RawMessage(`[]`), Links: json.RawMessage(`[]`), Config: json.RawMessage(`{}`)}
	if err := db.Create(&alice).Error; err != nil {
		t.Fatal(err)
	}

	sgPanel := newMockNodePanel(nil)
	sgSrv := sgPanel.server(t)

	jpPanel := newMockNodePanel(nil)
	jpPanel.fail = true
	jpSrv := jpPanel.server(t)

	sgNode := model.Node{Name: "sg", APIURL: sgSrv.URL, Token: "t", InboundTags: json.RawMessage(`["vless-in"]`), Enabled: true, LastError: "dial timeout"}
	jpNode := model.Node{Name: "jp", APIURL: jpSrv.URL, Token: "t", InboundTags: json.RawMessage(`["vless-in"]`), Enabled: true}
	offNode := model.Node{Name: "off", APIURL: "http://127.0.0.1:1", Token: "t", InboundTags: json.RawMessage(`["vless-in"]`), Enabled: true, LastError: "disable failed"}
	for _, n := range []*model.Node{&sgNode, &jpNode, &offNode} {
		if err := db.Create(n).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&model.Node{}).Where("id = ?", offNode.Id).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}

	err := (&NodeService{}).RefreshRemoteUsage()
	if err == nil {
		t.Fatal("expected error because jp node failed")
	}

	var gotSG, gotJP, gotOff model.Node
	_ = db.First(&gotSG, sgNode.Id).Error
	_ = db.First(&gotJP, jpNode.Id).Error
	_ = db.First(&gotOff, offNode.Id).Error

	if gotSG.LastError != "" {
		t.Fatalf("sg LastError = %q, want empty after successful reconciliation", gotSG.LastError)
	}
	if len(sgPanel.saves) != 1 || sgPanel.saves[0] != "new" {
		t.Fatalf("sg saves = %v, want [new] for missing local client", sgPanel.saves)
	}
	if gotJP.LastError == "" {
		t.Fatal("jp LastError should remain populated after failure")
	}
	if gotOff.LastError != "disable failed" {
		t.Fatalf("disabled node LastError = %q, want preserved", gotOff.LastError)
	}
}

func TestPerClientResetWithZeroLocalUsageResetsRemoteNode(t *testing.T) {
	nodesSettingTestDB(t)
	enableNodesSetting(t, true)
	db := database.GetDB()

	alice := model.Client{
		Name: "alice", Enable: true, Up: 0, Down: 0,
		Inbounds: json.RawMessage(`[]`), Links: json.RawMessage(`[]`), Config: json.RawMessage(`{}`),
	}
	if err := db.Create(&alice).Error; err != nil {
		t.Fatal(err)
	}

	sgPanel := newMockNodePanel([]model.Client{{Id: 42, Name: "alice", Enable: true, Up: 1500, Down: 2500}})
	sgSrv := sgPanel.server(t)
	sgNode := model.Node{Name: "sg", APIURL: sgSrv.URL, Token: "t", InboundTags: json.RawMessage(`["vless-in"]`), Enabled: true}
	if err := db.Create(&sgNode).Error; err != nil {
		t.Fatal(err)
	}
	mapping := model.NodeClient{NodeId: sgNode.Id, ClientId: alice.Id, RemoteClientId: 42, Up: 1500, Down: 2500}
	if err := db.Create(&mapping).Error; err != nil {
		t.Fatal(err)
	}

	// Simulate clicking Reset Usage in the client modal when central up/down were already 0.
	editPayload, _ := json.Marshal(model.Client{
		Id: alice.Id, Name: "alice", Enable: true, Up: 0, Down: 0,
		Inbounds: json.RawMessage(`[]`), Links: json.RawMessage(`[]`), Config: json.RawMessage(`{}`),
	})
	cs := &ClientService{}
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, err := cs.Save(tx, "edit", editPayload, "central.example.com")
		return err
	}); err != nil {
		t.Fatalf("ClientService.Save edit: %v", err)
	}

	var updatedMapping model.NodeClient
	_ = db.First(&updatedMapping, mapping.Id).Error
	if updatedMapping.CentralUp != -1 {
		t.Fatalf("CentralUp = %d, want -1 pending reset marker", updatedMapping.CentralUp)
	}

	if err := (&NodeService{}).RefreshRemoteUsage(); err != nil {
		t.Fatalf("RefreshRemoteUsage: %v", err)
	}
	if len(sgPanel.resets) != 1 || len(sgPanel.resets[0]) != 1 || sgPanel.resets[0][0] != 42 {
		t.Fatalf("remote resets = %v, want [[42]]", sgPanel.resets)
	}
	_ = db.First(&updatedMapping, mapping.Id).Error
	if updatedMapping.Up != 0 || updatedMapping.Down != 0 || updatedMapping.TotalUp != 1500 || updatedMapping.TotalDown != 2500 || updatedMapping.CentralUp != 0 {
		t.Fatalf("post-reset mapping = %+v, want zero active usage and cleared marker", updatedMapping)
	}
}

func TestResetAllManagedTrafficUpdatesCachedUsageAndRecoversOfflineNode(t *testing.T) {
	nodesSettingTestDB(t)
	enableNodesSetting(t, true)
	db := database.GetDB()

	alice := model.Client{
		Name: "alice", Enable: true, Up: 0, Down: 0,
		Inbounds: json.RawMessage(`[]`), Links: json.RawMessage(`[]`), Config: json.RawMessage(`{}`),
	}
	if err := db.Create(&alice).Error; err != nil {
		t.Fatal(err)
	}

	sgPanel := newMockNodePanel([]model.Client{{Id: 42, Name: "alice", Enable: true, Up: 600, Down: 400}})
	sgSrv := sgPanel.server(t)
	jpPanel := newMockNodePanel([]model.Client{{Id: 77, Name: "alice", Enable: true, Up: 900, Down: 300}})
	jpPanel.fail = true
	jpSrv := jpPanel.server(t)

	sgNode := model.Node{Name: "sg", APIURL: sgSrv.URL, Token: "t", InboundTags: json.RawMessage(`["vless-in"]`), Enabled: true}
	jpNode := model.Node{Name: "jp", APIURL: jpSrv.URL, Token: "t", InboundTags: json.RawMessage(`["vless-in"]`), Enabled: true}
	if err := db.Create(&sgNode).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&jpNode).Error; err != nil {
		t.Fatal(err)
	}
	sgMap := model.NodeClient{NodeId: sgNode.Id, ClientId: alice.Id, RemoteClientId: 42, Up: 600, Down: 400}
	jpMap := model.NodeClient{NodeId: jpNode.Id, ClientId: alice.Id, RemoteClientId: 77, Up: 900, Down: 300}
	if err := db.Create(&sgMap).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&jpMap).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := (&ClientService{}).ResetAllClientsTraffic(); err != nil {
		t.Fatalf("ResetAllClientsTraffic: %v", err)
	}
	if err := (&NodeService{}).ResetAllManagedTraffic(); err == nil {
		t.Fatal("expected error because jp node was down")
	}

	// Online node mapping must zero immediately in local cache.
	_ = db.First(&sgMap, sgMap.Id).Error
	if sgMap.Up != 0 || sgMap.Down != 0 || sgMap.TotalUp != 600 || sgMap.TotalDown != 400 || sgMap.CentralUp != 0 {
		t.Fatalf("sg mapping after global reset = %+v", sgMap)
	}

	// Offline node later recovers; next RefreshRemoteUsage must still reset it.
	jpPanel.mu.Lock()
	jpPanel.fail = false
	jpPanel.mu.Unlock()
	if err := (&NodeService{}).RefreshRemoteUsage(); err != nil {
		t.Fatalf("RefreshRemoteUsage after recovery: %v", err)
	}
	if len(jpPanel.resets) != 1 || jpPanel.resets[0][0] != 77 {
		t.Fatalf("jp resets after recovery = %v, want [[77]]", jpPanel.resets)
	}
}
