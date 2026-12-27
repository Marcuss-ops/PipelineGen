package script

import (
	"net/http/httptest"

	"github.com/gin-gonic/gin"
)

func newTestRecorder() *httptest.ResponseRecorder {
	return httptest.NewRecorder()
}

func newTestGinContext(w *httptest.ResponseRecorder) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(w)
	return c
}
