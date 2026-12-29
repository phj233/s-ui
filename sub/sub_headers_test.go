package sub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/service"
	"github.com/gin-gonic/gin"
)

func subNodesTestDB(t *testing.T, enabled bool) {
	t.Helper()
	if err := database.InitDB(filepath.Join(t.TempDir(), "test.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := database.GetDB().DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	setting := &service.SettingService{}
	val := "false"
	if enabled {
		val = "true"
	}
	payload, _ := json.Marshal(map[string]string{"nodesEnabled": val})
	if err := setting.Save(database.GetDB(), payload); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := setting.LoadNodesEnabled(); err != nil {
		t.Fatalf("LoadNodesEnabled: %v", err)
	}
	t.Cleanup(func() {
		off, _ := json.Marshal(map[string]string{"nodesEnabled": "false"})
		_ = setting.Save(database.GetDB(), off)
		_ = setting.LoadNodesEnabled()
	})
}

func TestSubHeadersAggregateRemoteNodeUsage(t *testing.T) {
	subNodesTestDB(t, true)
	db := database.GetDB()

	client := model.Client{
		Name:     "alice",
		Enable:   true,
		Up:       100,
		Down:     200,
		Volume:   5000,
		Expiry:   1900000000,
		Inbounds: json.RawMessage(`[]`),
		Links:    json.RawMessage(`[]`),
		Config:   json.RawMessage(`{}`),
	}
	if err := db.Create(&client).Error; err != nil {
		t.Fatal(err)
	}

	enabledNode := model.Node{
		Name:        "sg",
		APIURL:      "https://sg.example.com",
		Token:       "tok",
		InboundTags: json.RawMessage(`["vless"]`),
		Enabled:     true,
	}
	disabledNode := model.Node{
		Name:        "hk",
		APIURL:      "https://hk.example.com",
		Token:       "tok",
		InboundTags: json.RawMessage(`["vless"]`),
		Enabled:     true,
	}
	if err := db.Create(&enabledNode).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&disabledNode).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Node{}).Where("id = ?", disabledNode.Id).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}

	mappings := []model.NodeClient{
		{NodeId: enabledNode.Id, ClientId: client.Id, RemoteClientId: 10, Up: 1000, Down: 2000},
		{NodeId: disabledNode.Id, ClientId: client.Id, RemoteClientId: 11, Up: 9000, Down: 9000},
	}
	if err := db.Create(&mappings).Error; err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewSubHandler(r.Group("/sub"))

	req := httptest.NewRequest(http.MethodHead, "/sub/alice", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
	}
	got := rec.Header().Get("Subscription-Userinfo")
	want := "upload=1100; download=2200; total=5000; expire=1900000000"
	if got != want {
		t.Fatalf("Subscription-Userinfo = %q, want %q", got, want)
	}
}
