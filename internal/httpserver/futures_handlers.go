package httpserver

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/howiedata/aowugong-go/internal/auth"
	"github.com/howiedata/aowugong-go/internal/finance/futures"
	"github.com/howiedata/aowugong-go/internal/rbac"
)

type futuresHandlers struct {
	service *futures.Service
}

// registerFuturesRoutes 注册股指期货只读概览、每日快照和移仓计划接口。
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
		routes.Post("/refresh", handlers.refresh)
		routes.Get("/snapshots", handlers.snapshots)
		routes.Get("/rolls", handlers.rolls)
	})
}

// overview 返回当前持仓、最新行情和风险指标，不写每日快照。
func (h futuresHandlers) overview(w http.ResponseWriter, request *http.Request) {
	// 1. 行情或数据库失败时返回明确错误，页面不能把空结果显示成安全状态。
	result, err := h.service.Overview(request.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "futures_overview_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// refresh 刷新行情、保存当日快照并返回最新概览。
func (h futuresHandlers) refresh(w http.ResponseWriter, request *http.Request) {
	// 1. 页面刷新和每日任务共用同一快照写入逻辑。
	result, err := h.service.Refresh(request.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "futures_refresh_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// snapshots 返回每日风险与收益快照的分页结果。
func (h futuresHandlers) snapshots(w http.ResponseWriter, request *http.Request) {
	// 1. 约束分页参数，风险表和收益表统一每页 5 行。
	page, pageSize := 1, 5
	if value := request.URL.Query().Get("page"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "invalid_request", "page 必须大于零")
			return
		}
		page = parsed
	}
	if value := request.URL.Query().Get("page_size"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 50 {
			writeError(w, http.StatusBadRequest, "invalid_request", "page_size 必须在 1 到 50 之间")
			return
		}
		pageSize = parsed
	}
	result, err := h.service.Snapshots(request.Context(), page, pageSize)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "futures_snapshots_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// rolls 返回历史移仓和当前持仓的未来移仓计划。
func (h futuresHandlers) rolls(w http.ResponseWriter, request *http.Request) {
	result, err := h.service.Rolls(request.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "futures_rolls_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}
