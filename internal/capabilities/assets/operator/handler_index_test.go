package operator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type indexHealthInventoryReader struct {
	facets *AssetInventoryFacets
	err    error
}

func (f *indexHealthInventoryReader) List(context.Context, AssetInventoryQuery) (AssetInventoryPage, error) {
	return AssetInventoryPage{}, nil
}
func (f *indexHealthInventoryReader) Get(context.Context, string) (*AssetInspection, error) {
	return nil, nil
}
func (f *indexHealthInventoryReader) Facets(context.Context) (*AssetInventoryFacets, error) {
	return f.facets, f.err
}

func TestIndexHealth_ReportsPostgresCounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(Dependencies{ReadModel: &indexHealthInventoryReader{facets: &AssetInventoryFacets{
		IndexStates: []FacetGroup{
			{Code: "INDEXED", Count: 235},
			{Code: "EMBEDDED", Count: 0},
			{Code: "DISCOVERED", Count: 0},
			{Code: "FAILED", Count: 0},
		},
	}}}, zap.NewNop())

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/assets/operator/index-health", nil)
	h.handleIndexHealth(c)

	require.Equal(t, http.StatusOK, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "postgres", body["backend"])
	require.NotEmpty(t, body["measured_at"])
	catalog := body["catalog"].(map[string]any)
	require.Equal(t, float64(235), catalog["total"])
	byState := catalog["by_index_state"].(map[string]any)
	require.Equal(t, float64(235), byState["INDEXED"])
}

func TestIndexHealth_FailsClosedWithoutReader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(Dependencies{}, zap.NewNop())
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/assets/operator/index-health", nil)
	h.handleIndexHealth(c)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}
