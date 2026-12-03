package httpserver

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/howiedata/aowugong-go/internal/auth"
	"github.com/howiedata/aowugong-go/internal/finance/futures"
	"github.com/howiedata/aowugong-go/internal/rbac"
)

const maxFuturesRequestBytes = 1 << 20

type futuresHandlers struct {
	service *futures.Service
}

// registerFuturesRoutes 注册股指期货概览和持仓保存接口。
// 输入：router 是 API 路由器，authService 和 rbacService 提供访问控制，service 提供期货业务。
// 输出：无。
// 副作用：修改路由注册表。
func registerFuturesRoutes(router chi.Router, authService *auth.Service, rbacService *rbac.Service, service *futures.Service) {
	// 1. 所有接口都要求登录和股指期货页面权限。
	handlers := futuresHandlers{service: service}
	router.Route("/api/v1/finance/futures", func(routes chi.Router) {
		routes.Use(authenticate(authService))
		routes.Use(requirePermission(rbacService, rbac.PermissionFinanceFutures))
		routes.Get("/overview", handlers.overview)
		routes.Post("/refresh", handlers.overview)
		routes.Put("/position", handlers.save)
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

// save 保存当前唯一持仓并返回刷新后的概览。
func (h futuresHandlers) save(w http.ResponseWriter, request *http.Request) {
	// 1. 限制请求体并拒绝未知字段，避免静默忽略页面参数。
	request.Body = http.MaxBytesReader(w, request.Body, maxFuturesRequestBytes)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input futures.Input
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "期货持仓请求无效")
		return
	}

	// 2. 保存后立即返回新行情和风险结果。
	result, err := h.service.SavePosition(request.Context(), input, input.EntryAt, input.EquityAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "futures_save_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}
