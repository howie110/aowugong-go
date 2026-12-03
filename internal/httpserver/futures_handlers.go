package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/howiedata/aowugong-go/internal/auth"
	"github.com/howiedata/aowugong-go/internal/finance/futures"
	"github.com/howiedata/aowugong-go/internal/rbac"
)

type futuresHandlers struct {
	service *futures.Service
}

// registerFuturesRoutes 注册股指期货只读概览接口。
// 输入：router 是 API 路由器，authService 和 rbacService 提供访问控制，service 提供期货业务。
// 输出：无。
// 副作用：修改路由注册表。
func registerFuturesRoutes(router chi.Router, authService *auth.Service, rbacService *rbac.Service, service *futures.Service) {
	// 1. 所有接口都要求登录和股指期货页面权限；持仓由运维初始化，不开放页面写入。
	handlers := futuresHandlers{service: service}
	router.Route("/api/v1/finance/futures", func(routes chi.Router) {
		routes.Use(authenticate(authService))
		routes.Use(requirePermission(rbacService, rbac.PermissionFinanceFutures))
		routes.Get("/overview", handlers.overview)
		routes.Post("/refresh", handlers.overview)
	})
}

// overview 返回当前持仓、最新行情和风险指标。
func (h futuresHandlers) overview(w http.ResponseWriter, request *http.Request) {
	// 1. 行情或数据库失败时返回明确错误，页面不能把空结果显示成安全状态。
	result, err := h.service.Overview(request.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "futures_overview_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}
