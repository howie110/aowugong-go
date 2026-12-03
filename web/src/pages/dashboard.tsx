const TrajectoryPage = lazy(() => import("@/pages/trajectory").then(module => ({ default: module.TrajectoryPage })));
const ReceiptSplitPage = lazy(() => import("@/pages/receipt-split").then(module => ({ default:module.ReceiptSplitPage })));
const AnalyticsPage = lazy(() => import("@/pages/analytics").then((module) => ({ default: module.AnalyticsPage })));
import { requestWorkbenchNavigation } from "@/lib/navigation-guard";
import { type ReactNode, Suspense, lazy, useEffect, useState } from "react";

import { pageLabelMap } from "@/components/layout/app-navigation";
import { AppShell } from "@/components/layout/app-shell";
import { UserProfile, getProfile } from "@/lib/auth";
import {
  ApiError,
  type FinanceDashboardPageKey,
  type FinancePageData,
  type FinancePageKey,
  fetchFinancePage,
  getFinancePageFromPath,
  getFinancePagePath,
} from "@/lib/finance";
import { canAccessPage } from "@/lib/permissions";
import {
  BacktestContent,
  DataContent,
  ErrorCard,
  JobsContent,
  LoadingCard,
  NotificationsContent,
  OverviewContent,
  TradingContent,
} from "./dashboard/finance-content";
import { PageHeader } from "./dashboard/page-header";

const BlogStatusPage = lazy(() => import("@/pages/blog-status").then((module) => ({ default: module.BlogStatusPage })));
const PositionUploadPage = lazy(() => import("@/pages/finance/position-upload").then((module) => ({ default: module.PositionUploadPage })));
const FuturesPage = lazy(() => import("@/pages/finance/futures").then((module) => ({ default: module.FuturesPage })));
const StockAnalysisPage = lazy(() => import("@/pages/finance/stock-analysis").then((module) => ({ default: module.StockAnalysisPage })));
const ArticleFetchPage = lazy(() => import("@/pages/finance/article-fetch").then((module) => ({ default: module.ArticleFetchPage })));
const ArticleAnalysisPage = lazy(() => import("@/pages/finance/article-analysis").then((module) => ({ default: module.ArticleAnalysisPage })));
const WeReadPage = lazy(() => import("@/pages/weread").then((module) => ({ default: module.WeReadPage })));
const MahjongPage = lazy(() => import("@/pages/mahjong").then((module) => ({ default: module.MahjongPage })));
const SubscriptionsPage = lazy(() => import("@/pages/subscriptions").then((module) => ({ default: module.SubscriptionsPage })));
const ChatArchivePage = lazy(() => import("@/pages/chat-archive").then((module) => ({ default: module.ChatArchivePage })));
const WorkPage = lazy(() => import("@/pages/work").then((module) => ({ default: module.WorkPage })));
const PermissionsPage = lazy(() => import("@/pages/permissions").then((module) => ({ default: module.PermissionsPage })));
const MonitoringPage = lazy(() => import("@/pages/monitoring").then((module) => ({ default: module.MonitoringPage })));
const DatabasePage = lazy(() => import("@/pages/database").then((module) => ({ default: module.DatabasePage })));
const VPNDistributionPage = lazy(() => import("@/pages/vpn").then((module) => ({ default: module.VPNDistributionPage })));
const VPNResourcesPage = lazy(() => import("@/pages/vpn").then((module) => ({ default: module.VPNResourcesPage })));

const dashboardDataPages = ["overview", "backtest", "data", "jobs", "trading", "notifications"] as const;
const dashboardDataPageSet = new Set<FinancePageKey>(dashboardDataPages);

function isDashboardDataPage(pageKey: FinancePageKey): pageKey is FinanceDashboardPageKey {
  return dashboardDataPageSet.has(pageKey);
}

const pageOrder: FinancePageKey[] = [
  "overview",
 "blogStatus",
  "work",
  "articleAnalysis",
  "articleFetch",
  "stockAnalysis",
  "positions",
  "futures",
  "weread",
  "mahjong",
  "subscriptions",
  "trajectory",
  "receiptSplit",
  "analytics",
  "chatArchive",
  "backtest",
  "data",
  "jobs",
  "trading",
  "notifications",
  "monitoring",
  "database",
  "vpnDistribution",
  "vpnResources",
  "permissions",
];

type DashboardPageProps = {
  initialPage: FinancePageKey;
};

export function DashboardPage({ initialPage }: DashboardPageProps) {
  const [user, setUser] = useState<UserProfile | null>(null);
  const [activePage, setActivePage] = useState<FinancePageKey>(initialPage);
  const [pageData, setPageData] = useState<FinancePageData | null>(null);
  const [pageError, setPageError] = useState<string | null>(null);
  const [isReady, setIsReady] = useState(false);
  const [isPageLoading, setIsPageLoading] = useState(false);
  const [isStockAnalysisMasked, setIsStockAnalysisMasked] = useState(true);

  useEffect(() => {
    document.title = `嗷呜公-${pageLabelMap[activePage]}`;
  }, [activePage]);

  useEffect(() => {
    getProfile()
      .then(setUser)
      .catch(() => {
        window.location.href = "/login";
      })
      .finally(() => setIsReady(true));
  }, []);

  useEffect(() => {
    if (!isReady) {
      return;
    }
    let isCancelled = false;
    setPageData(null);
    setPageError(null);
    if (user && !canAccessPage(user, activePage)) {
      const fallbackPage = getFirstAccessiblePage(user);
      if (fallbackPage && fallbackPage !== activePage) {
        window.history.replaceState({}, "", getFinancePagePath(fallbackPage));
        setActivePage(fallbackPage);
        setIsPageLoading(false);
        return () => {
          isCancelled = true;
        };
      }
      setPageError("没有访问权限");
      setIsPageLoading(false);
      return () => {
        isCancelled = true;
      };
    }
    if (!isDashboardDataPage(activePage)) {
      setIsPageLoading(false);
      return () => {
        isCancelled = true;
      };
    }
    setIsPageLoading(true);
    fetchFinancePage(activePage)
      .then((data) => {
        if (!isCancelled) {
          setPageData(data);
        }
      })
      .catch((error) => {
        if (isCancelled) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          window.location.href = "/login";
          return;
        }
        setPageData(null);
        setPageError(error instanceof Error ? error.message : "获取页面数据失败");
      })
      .finally(() => {
        if (!isCancelled) {
          setIsPageLoading(false);
        }
      });
    return () => {
      isCancelled = true;
    };
  }, [activePage, isReady, user]);

  useEffect(() => {
    function handlePopState() {
      const nextPage = getFinancePageFromPath(window.location.pathname);
      if (nextPage !== activePage && !requestWorkbenchNavigation()) {
        window.history.pushState({}, "", getFinancePagePath(activePage));
        return;
      }
      setActivePage(nextPage);
    }

    window.addEventListener("popstate", handlePopState);
    return () => window.removeEventListener("popstate", handlePopState);
  }, [activePage]);

  useEffect(() => {
    setIsStockAnalysisMasked(true);
  }, [activePage]);

  function handleNavigate(pageKey: FinancePageKey) {
    if (pageKey === activePage || !requestWorkbenchNavigation()) return;
    const path = getFinancePagePath(pageKey);
    window.history.pushState({}, "", path);
    setActivePage(pageKey);
  }

  if (!isReady) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
        正在进入控制台...
      </div>
    );
  }

  return (
    <AppShell user={user} activePage={activePage} onNavigate={handleNavigate}>
      <div className="space-y-6 p-4 md:p-6">
        <PageHeader
          pageData={pageData}
          pageKey={activePage}
          isStockAnalysisMasked={isStockAnalysisMasked}
          onToggleStockAnalysisMask={() => setIsStockAnalysisMasked((value) => !value)}
        />
        {pageError ? (
          <ErrorCard message={pageError} />
        ) : isDashboardDataPage(activePage) && (isPageLoading || !pageData) ? (
          <LoadingCard />
        ) : (
          <Suspense fallback={<LoadingCard />}>
            <FinancePageBody pageKey={activePage} pageData={pageData} isStockAnalysisMasked={isStockAnalysisMasked} />
          </Suspense>
        )}
      </div>
    </AppShell>
  );
}

function FinancePageBody({
  pageKey,
  pageData,
  isStockAnalysisMasked,
}: {
  pageKey: FinancePageKey;
  pageData: FinancePageData | null;
  isStockAnalysisMasked: boolean;
}) {
  const selfManagedComponents: Record<Exclude<FinancePageKey, FinanceDashboardPageKey>, () => ReactNode> = {
    blogStatus: () => <BlogStatusPage />,
    weread: () => <WeReadPage />,
    mahjong: () => <MahjongPage />,
    subscriptions: () => <SubscriptionsPage />,
    trajectory: () => <TrajectoryPage />,
    receiptSplit: () => <ReceiptSplitPage />,
    analytics: () => <AnalyticsPage />,
    chatArchive: () => <ChatArchivePage />,
    work: () => <WorkPage />,
    positions: () => <PositionUploadPage />,
    futures: () => <FuturesPage />,
    stockAnalysis: () => <StockAnalysisPage isSensitiveMasked={isStockAnalysisMasked} />,
    articleAnalysis: () => <ArticleAnalysisPage />,
    articleFetch: () => <ArticleFetchPage />,
    permissions: () => <PermissionsPage />,
    monitoring: () => <MonitoringPage />,
    database: () => <DatabasePage />,
    vpnDistribution: () => <VPNDistributionPage />,
    vpnResources: () => <VPNResourcesPage />,
  };
  const dashboardComponents: Record<FinanceDashboardPageKey, (data: FinancePageData) => ReactNode> = {
    overview: (data) => <OverviewContent pageData={data} />,
    backtest: (data) => <BacktestContent pageData={data} />,
    data: (data) => <DataContent pageData={data} />,
    jobs: (data) => <JobsContent pageData={data} />,
    trading: (data) => <TradingContent pageData={data} />,
    notifications: (data) => <NotificationsContent pageData={data} />,
  };
  if (isDashboardDataPage(pageKey)) {
    if (!pageData) {
      return <LoadingCard />;
    }
    return dashboardComponents[pageKey](pageData);
  }
  return selfManagedComponents[pageKey]();
}

function getFirstAccessiblePage(user: UserProfile) {
  return pageOrder.find((pageKey) => canAccessPage(user, pageKey));
}
